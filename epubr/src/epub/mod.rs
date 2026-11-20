use include_dir::{Dir, include_dir};
use once_cell::sync::Lazy;
use percent_encoding::{NON_ALPHANUMERIC, percent_decode_str, utf8_percent_encode};
use rbook::Epub;
use rbook::ebook::element::Href;
use std::borrow::Cow;
use std::fs;
use std::io::{Cursor, Read, Write};
use std::path::{Path, PathBuf};
use std::sync::Mutex;
use tempfile::TempDir;
use zip::{ZipArchive, ZipWriter};

static BIBI_DIR: Dir<'_> = include_dir!("$CARGO_MANIFEST_DIR/assets/bibi");

/// The custom-protocol handler reads from this slot to serve the currently
/// open book under `bibi://localhost/bibi-bookshelf/<name>`. It's swapped in
/// by `EpubBook::open` and replaced when a different book is opened.
static CURRENT_BOOK: Lazy<Mutex<Option<(String, Vec<u8>)>>> = Lazy::new(|| Mutex::new(None));

#[derive(Debug, Clone, PartialEq)]
pub struct SpineItem {
    pub href: String,
    pub manifest_id: String,
}

#[derive(Debug, Clone, PartialEq)]
pub struct TocEntry {
    pub label: String,
    pub href: String,
    pub children: Vec<TocEntry>,
}

#[derive(Debug)]
pub struct EpubBook {
    _temp_dir: TempDir,
    base_path: PathBuf,
    bibi_url: String,
    pub title: Option<String>,
    pub creator: Option<String>,
    pub language: Option<String>,
    pub spine: Vec<SpineItem>,
    pub toc: Vec<TocEntry>,
}

impl PartialEq for EpubBook {
    fn eq(&self, other: &Self) -> bool {
        self.base_path == other.base_path
            && self.bibi_url == other.bibi_url
            && self.title == other.title
            && self.creator == other.creator
            && self.language == other.language
            && self.spine == other.spine
            && self.toc == other.toc
    }
}

impl EpubBook {
    #[cfg(test)]
    pub(crate) fn test_with_title(title: Option<String>) -> Self {
        let temp_dir = tempfile::tempdir().expect("tempdir");
        let base_path = temp_dir.path().to_path_buf();
        Self {
            _temp_dir: temp_dir,
            base_path,
            bibi_url: "bibi://localhost/bibi/index.html?book=/bibi-bookshelf/test.epub".into(),
            title,
            creator: None,
            language: None,
            spine: vec![],
            toc: vec![],
        }
    }

    pub fn open(path: &Path) -> anyhow::Result<Self> {
        let epub = Epub::open(path)?;
        let temp_dir = tempfile::tempdir()?;
        let temp_path = temp_dir.path().to_path_buf();

        for entry in epub.manifest().iter() {
            let bytes = entry.read_bytes()?;
            let file_path = container_href_to_path(&temp_path, entry.href());
            if let Some(parent) = file_path.parent() {
                fs::create_dir_all(parent)?;
            }
            fs::write(&file_path, bytes)?;
        }

        let mut spine = Vec::new();
        for i in 0..epub.spine().len() {
            if let Some(spine_entry) = epub.spine().get(i) {
                if let Some(manifest_entry) = spine_entry.manifest_entry() {
                    let href = manifest_entry.href().path().decode().to_string();
                    spine.push(SpineItem {
                        href,
                        manifest_id: spine_entry.idref().to_string(),
                    });
                }
            }
        }

        let title = epub.metadata().title().map(|t| t.value().to_string());
        let creator = epub
            .metadata()
            .creators()
            .next()
            .map(|c| c.value().to_string());
        let language = epub.metadata().language().map(|l| l.value().to_string());

        let toc = build_toc(&epub, &temp_path);

        let book_name = bookshelf_file_name(path)?;
        let raw_book_bytes = fs::read(path)?;
        let book_bytes = fix_epub_cover_aspect_ratio(raw_book_bytes.clone()).unwrap_or_else(|e| {
            tracing::warn!("Failed to normalize EPUB cover aspect ratio: {e}");
            raw_book_bytes
        });
        if let Ok(mut slot) = CURRENT_BOOK.lock() {
            *slot = Some((book_name.clone(), book_bytes));
        }

        let encoded_book_name = utf8_percent_encode(&book_name, NON_ALPHANUMERIC).to_string();
        let bibi_url = format!(
            "bibi://localhost/bibi/index.html?book=/bibi-bookshelf/{}",
            encoded_book_name
        );

        Ok(EpubBook {
            _temp_dir: temp_dir,
            base_path: temp_path.to_path_buf(),
            bibi_url,
            title,
            creator,
            language,
            spine,
            toc,
        })
    }

    pub fn bibi_url(&self) -> &str {
        &self.bibi_url
    }

    /// Returns the TOC label that the given spine index belongs to.
    /// If a TOC entry's href matches a spine item, that label applies to that
    /// spine and any subsequent spines until the next matching TOC entry.
    pub fn section_label_for_spine(&self, index: usize) -> Option<String> {
        let mut flat: Vec<(String, String)> = Vec::new();
        flatten_toc(&self.toc, &mut flat);

        let mut current: Option<String> = None;
        for i in 0..=index {
            let Some(spine) = self.spine.get(i) else {
                break;
            };
            let spine_path = normalize_href(&spine.href);
            for (toc_path, label) in &flat {
                if normalize_href(toc_path) == spine_path {
                    current = Some(label.clone());
                    break;
                }
            }
        }
        current
    }

    #[cfg(test)]
    pub fn spine_path(&self, index: usize) -> Option<PathBuf> {
        self.spine
            .get(index)
            .map(|item| self.base_path.join(item.href.trim_start_matches('/')))
    }
}

pub struct BibiResponse {
    pub status: u16,
    pub content_type: &'static str,
    pub body: Cow<'static, [u8]>,
    /// Total resource size (used for `Content-Range` on 206 responses).
    pub total_len: u64,
    /// `Some((start, end_inclusive))` when the response is a 206 partial.
    pub range: Option<(u64, u64)>,
}

/// Resolve a `bibi://` request to a response. Returns `None` when the path
/// is unknown — caller should respond with 404.
///
/// `range_header` is the value of the `Range:` request header, if any. bibi
/// reads EPUBs (zip files) through `XMLHttpRequest` with `Range` and expects
/// HTTP 206 back, so honoring this header is required for the book to load.
///
/// Layout:
///   `bibi://localhost/bibi/...`            → embedded BIBI_DIR asset
///   `bibi://localhost/bibi-bookshelf/<n>`  → currently open book bytes
pub fn resolve_bibi_request(uri: &str, range_header: Option<&str>) -> Option<BibiResponse> {
    let after_scheme = uri.strip_prefix("bibi://")?;
    let path_and_query = after_scheme.split_once('/').map(|(_, rest)| rest)?;
    let path = path_and_query
        .split(['?', '#'])
        .next()
        .unwrap_or(path_and_query);

    if let Some(rest) = path.strip_prefix("bibi/") {
        let safe = sanitize_request_path(rest);
        let safe_str = safe.to_str()?;
        let file = BIBI_DIR.get_file(safe_str)?;
        let bytes = file.contents();
        return Some(maybe_partial(
            Cow::Borrowed(bytes),
            mime_for_path(Path::new(safe_str)),
            range_header,
        ));
    }

    if let Some(rest) = path.strip_prefix("bibi-bookshelf/") {
        let requested_name = percent_decode_str(rest).decode_utf8().ok()?;
        let slot = CURRENT_BOOK.lock().ok()?;
        let (name, bytes) = slot.as_ref()?;
        if requested_name == name.as_str() {
            // Clone is unavoidable: the lock must be released before we hand
            // bytes to wry, since the response outlives this function.
            let owned = bytes.clone();
            return Some(maybe_partial(
                Cow::Owned(owned),
                "application/epub+zip",
                range_header,
            ));
        }
    }

    None
}

fn maybe_partial(
    full: Cow<'static, [u8]>,
    content_type: &'static str,
    range_header: Option<&str>,
) -> BibiResponse {
    let total_len = full.len() as u64;
    let Some(header) = range_header else {
        return BibiResponse {
            status: 200,
            content_type,
            body: full,
            total_len,
            range: None,
        };
    };
    match parse_byte_range(header, total_len) {
        Some((start, end)) => {
            let slice = full[start as usize..=end as usize].to_vec();
            BibiResponse {
                status: 206,
                content_type,
                body: Cow::Owned(slice),
                total_len,
                range: Some((start, end)),
            }
        }
        None => BibiResponse {
            status: 200,
            content_type,
            body: full,
            total_len,
            range: None,
        },
    }
}

/// Parse the subset of `Range:` syntax bibi actually emits — single
/// `bytes=START-END` or `bytes=START-`. Returns `(start, end_inclusive)`
/// clamped to `total_len`. Returns `None` for syntactically invalid or
/// out-of-range requests so the caller can fall back to a 200 reply.
fn parse_byte_range(header: &str, total_len: u64) -> Option<(u64, u64)> {
    let spec = header.trim().strip_prefix("bytes=")?;
    // Multi-range responses (multipart/byteranges) aren't worth implementing
    // for bibi's use case; the first range is enough.
    let first = spec.split(',').next()?.trim();
    let (start_str, end_str) = first.split_once('-')?;
    if start_str.is_empty() {
        // Suffix range "-N": last N bytes.
        let n: u64 = end_str.parse().ok()?;
        if n == 0 || total_len == 0 {
            return None;
        }
        let n = n.min(total_len);
        return Some((total_len - n, total_len - 1));
    }
    let start: u64 = start_str.parse().ok()?;
    if start >= total_len {
        return None;
    }
    let end = if end_str.is_empty() {
        total_len - 1
    } else {
        end_str.parse::<u64>().ok()?.min(total_len - 1)
    };
    if end < start {
        return None;
    }
    Some((start, end))
}

fn bookshelf_file_name(book_path: &Path) -> anyhow::Result<String> {
    let file_name = book_path
        .file_name()
        .and_then(|name| name.to_str())
        .ok_or_else(|| anyhow::anyhow!("EPUB path has no valid UTF-8 file name"))?;
    let sanitized: String = file_name
        .chars()
        .map(|ch| match ch {
            '/' | '\\' | ':' | '\0' => '_',
            _ => ch,
        })
        .collect();
    Ok(if sanitized.to_lowercase().ends_with(".epub") {
        sanitized
    } else {
        format!("{sanitized}.epub")
    })
}

fn fix_epub_cover_aspect_ratio(bytes: Vec<u8>) -> anyhow::Result<Vec<u8>> {
    let mut archive = ZipArchive::new(Cursor::new(bytes.as_slice()))?;
    let mut out = Cursor::new(Vec::with_capacity(bytes.len()));
    let mut writer = ZipWriter::new(&mut out);
    let mut changed = false;

    for i in 0..archive.len() {
        let mut file = archive.by_index(i)?;
        let name = file.name().to_string();
        let options = file.options();

        if file.is_dir() {
            writer.add_directory(&name, options)?;
            continue;
        }

        let mut data = Vec::new();
        file.read_to_end(&mut data)?;

        if is_html_like_path(&name) {
            if let Ok(text) = std::str::from_utf8(&data) {
                let fixed = text
                    .replace(
                        r#"preserveAspectRatio="none""#,
                        r#"preserveAspectRatio="xMidYMid meet""#,
                    )
                    .replace(
                        r#"preserveAspectRatio='none'"#,
                        r#"preserveAspectRatio="xMidYMid meet""#,
                    );
                if fixed != text {
                    data = fixed.into_bytes();
                    changed = true;
                }
            }
        }

        writer.start_file(&name, options)?;
        writer.write_all(&data)?;
    }

    writer.finish()?;
    Ok(if changed { out.into_inner() } else { bytes })
}

fn is_html_like_path(path: &str) -> bool {
    let lower = path.to_ascii_lowercase();
    lower.ends_with(".html") || lower.ends_with(".xhtml") || lower.ends_with(".htm")
}

fn sanitize_request_path(path: &str) -> PathBuf {
    path.split('/')
        .filter(|part| !part.is_empty() && *part != "." && *part != "..")
        .collect()
}

fn mime_for_path(path: &Path) -> &'static str {
    match path.extension().and_then(|ext| ext.to_str()).unwrap_or("") {
        "css" => "text/css; charset=utf-8",
        "epub" => "application/epub+zip",
        "gif" => "image/gif",
        "html" => "text/html; charset=utf-8",
        "js" => "text/javascript; charset=utf-8",
        "jpg" | "jpeg" => "image/jpeg",
        "png" => "image/png",
        "svg" => "image/svg+xml",
        "ttf" => "font/ttf",
        "woff" => "font/woff",
        "woff2" => "font/woff2",
        _ => "application/octet-stream",
    }
}

/// Normalize an href for cross-source comparison: strip leading slashes and
/// any URL fragment. EPUB sources are inconsistent about leading slashes —
/// rbook gives spine hrefs without one but TOC hrefs sometimes with one.
fn normalize_href(href: &str) -> String {
    let no_frag = href.split('#').next().unwrap_or(href);
    no_frag.trim_start_matches('/').to_string()
}

fn flatten_toc(entries: &[TocEntry], out: &mut Vec<(String, String)>) {
    for e in entries {
        let path = e.href.split('#').next().unwrap_or("").to_string();
        if !path.is_empty() {
            out.push((path, e.label.clone()));
        }
        flatten_toc(&e.children, out);
    }
}

fn build_toc(epub: &Epub, _temp_path: &Path) -> Vec<TocEntry> {
    let Some(root) = epub.toc().contents() else {
        return Vec::new();
    };
    root.iter().map(toc_entry_from_epub).collect()
}

fn toc_entry_from_epub(entry: rbook::epub::toc::EpubTocEntry) -> TocEntry {
    let label = entry.label().to_string();
    let href = entry
        .href()
        .map(|h| {
            let path = h.path().decode().trim_start_matches('/').to_string();
            match h.fragment() {
                Some(frag) => format!("{}#{}", path, frag),
                None => path,
            }
        })
        .unwrap_or_default();
    let children: Vec<TocEntry> = entry.iter().map(toc_entry_from_epub).collect();
    TocEntry {
        label,
        href,
        children,
    }
}

fn container_href_to_path(temp_path: &Path, href: Href<'_>) -> PathBuf {
    let decoded = href.path().decode();
    temp_path.join(decoded.trim_start_matches('/'))
}

#[cfg(test)]
mod tests {
    use super::EpubBook;
    use std::io::Read;
    use std::path::Path;

    #[test]
    fn extracts_manifest_resources_under_container_paths() {
        let book = EpubBook::open(Path::new("ai.epub")).unwrap();
        let first = book.spine_path(0).unwrap();
        assert!(first.ends_with("OEBPS/c0.xhtml"));
        assert!(first.exists());
    }

    #[test]
    fn preserves_nested_spine_document_location_for_relative_assets() {
        let book = EpubBook::open(Path::new("news.epub")).unwrap();
        let first = book.spine_path(0).unwrap();
        assert!(first.ends_with("EPUB/text/title_page.xhtml"));
        assert!(first.exists());
        let stylesheet = first
            .parent()
            .unwrap()
            .parent()
            .unwrap()
            .join("styles/style_v.css");
        assert!(stylesheet.exists());
    }

    #[test]
    fn section_label_resolves_for_some_spine_in_real_epub() {
        // For a real book, at least one spine entry should resolve to a
        // non-empty section label — otherwise the title bar will never show
        // a chapter name.
        for fixture in ["ai.epub", "news.epub"] {
            let book = EpubBook::open(Path::new(fixture)).unwrap();
            assert!(!book.spine.is_empty(), "{fixture}: empty spine");
            assert!(!book.toc.is_empty(), "{fixture}: empty toc — fixture bad?");

            let any_label = (0..book.spine.len())
                .filter_map(|i| book.section_label_for_spine(i))
                .find(|s| !s.is_empty());

            assert!(
                any_label.is_some(),
                "{fixture}: no spine resolved to a TOC label. \
                 spine[0..3]={:?} toc_paths={:?}",
                book.spine
                    .iter()
                    .take(3)
                    .map(|s| s.href.clone())
                    .collect::<Vec<_>>(),
                {
                    let mut flat = Vec::new();
                    super::flatten_toc(&book.toc, &mut flat);
                    flat.into_iter().take(5).map(|(p, _)| p).collect::<Vec<_>>()
                }
            );
        }
    }

    #[test]
    fn normalize_href_strips_leading_slash_and_fragment() {
        assert_eq!(super::normalize_href("/OEBPS/ch1.xhtml"), "OEBPS/ch1.xhtml");
        assert_eq!(super::normalize_href("OEBPS/ch1.xhtml"), "OEBPS/ch1.xhtml");
        assert_eq!(
            super::normalize_href("OEBPS/ch1.xhtml#sec2"),
            "OEBPS/ch1.xhtml"
        );
        assert_eq!(
            super::normalize_href("/EPUB/text/p.xhtml#a"),
            "EPUB/text/p.xhtml"
        );
    }

    #[test]
    fn resolve_bibi_serves_embedded_index_html() {
        let resp = super::resolve_bibi_request(
            "bibi://localhost/bibi/index.html?book=/bibi-bookshelf/ai.epub",
            None,
        )
        .expect("index.html should resolve");
        assert_eq!(resp.status, 200);
        assert!(resp.content_type.starts_with("text/html"));
        assert!(std::str::from_utf8(&resp.body).unwrap().contains("<html"));
    }

    #[test]
    fn resolve_bibi_serves_current_book_bytes() {
        let _book = EpubBook::open(Path::new("ai.epub")).unwrap();
        let resp = super::resolve_bibi_request("bibi://localhost/bibi-bookshelf/ai.epub", None)
            .expect("book should resolve");
        assert_eq!(resp.content_type, "application/epub+zip");
        assert!(!resp.body.is_empty());
        // EPUB files are ZIPs — magic bytes "PK".
        assert_eq!(&resp.body[..2], b"PK");
    }

    #[test]
    fn resolve_bibi_serves_percent_encoded_japanese_book_name() {
        let path = Path::new("はじめてのプラトン 批判と変革の哲学.epub");
        let book = EpubBook::open(path).unwrap();
        assert!(book.bibi_url().contains("%20"));
        assert!(book.bibi_url().contains("%E3%81"));

        let resp = super::resolve_bibi_request(
            "bibi://localhost/bibi-bookshelf/%E3%81%AF%E3%81%97%E3%82%99%E3%82%81%E3%81%A6%E3%81%AE%E3%83%95%E3%82%9A%E3%83%A9%E3%83%88%E3%83%B3%20%E6%89%B9%E5%88%A4%E3%81%A8%E5%A4%89%E9%9D%A9%E3%81%AE%E5%93%B2%E5%AD%A6.epub",
            None,
        )
        .expect("encoded Japanese book name should resolve");
        assert_eq!(resp.content_type, "application/epub+zip");
        assert_eq!(&resp.body[..2], b"PK");
    }

    #[test]
    fn served_epub_normalizes_cover_aspect_ratio() {
        let _book = EpubBook::open(Path::new("はじめてのプラトン 批判と変革の哲学.epub")).unwrap();
        let resp = super::resolve_bibi_request(
            "bibi://localhost/bibi-bookshelf/%E3%81%AF%E3%81%97%E3%82%99%E3%82%81%E3%81%A6%E3%81%AE%E3%83%95%E3%82%9A%E3%83%A9%E3%83%88%E3%83%B3%20%E6%89%B9%E5%88%A4%E3%81%A8%E5%A4%89%E9%9D%A9%E3%81%AE%E5%93%B2%E5%AD%A6.epub",
            None,
        )
        .expect("book should resolve");
        let mut archive = zip::ZipArchive::new(std::io::Cursor::new(resp.body)).unwrap();
        let mut titlepage = String::new();
        archive
            .by_name("titlepage.xhtml")
            .unwrap()
            .read_to_string(&mut titlepage)
            .unwrap();
        assert!(titlepage.contains(r#"preserveAspectRatio="xMidYMid meet""#));
        assert!(!titlepage.contains(r#"preserveAspectRatio="none""#));
    }

    #[test]
    fn resolve_bibi_honors_range_request_with_206() {
        let _book = EpubBook::open(Path::new("ai.epub")).unwrap();
        let resp = super::resolve_bibi_request(
            "bibi://localhost/bibi-bookshelf/ai.epub",
            Some("bytes=0-15"),
        )
        .expect("book should resolve");
        assert_eq!(resp.status, 206, "bibi requires 206 for ranged reads");
        assert_eq!(resp.body.len(), 16);
        assert_eq!(resp.range, Some((0, 15)));
        assert!(resp.total_len > 16);
        assert_eq!(&resp.body[..2], b"PK");
    }

    #[test]
    fn resolve_bibi_handles_open_ended_and_suffix_ranges() {
        let _book = EpubBook::open(Path::new("ai.epub")).unwrap();
        let total = super::resolve_bibi_request("bibi://localhost/bibi-bookshelf/ai.epub", None)
            .unwrap()
            .total_len;
        // Open-ended `bytes=N-` returns from N through end.
        let open = super::resolve_bibi_request(
            "bibi://localhost/bibi-bookshelf/ai.epub",
            Some("bytes=10-"),
        )
        .unwrap();
        assert_eq!(open.status, 206);
        assert_eq!(open.body.len() as u64, total - 10);
        // Suffix `bytes=-N` returns the last N bytes.
        let suffix = super::resolve_bibi_request(
            "bibi://localhost/bibi-bookshelf/ai.epub",
            Some("bytes=-32"),
        )
        .unwrap();
        assert_eq!(suffix.status, 206);
        assert_eq!(suffix.body.len(), 32);
        assert_eq!(suffix.range, Some((total - 32, total - 1)));
    }
}
