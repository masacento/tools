use include_dir::include_dir;
use once_cell::sync::Lazy;
use percent_encoding::{NON_ALPHANUMERIC, percent_decode_str, utf8_percent_encode};
use std::borrow::Cow;
use std::path::{Path, PathBuf};
use std::sync::Mutex;

static PDFJS_DIR: include_dir::Dir<'_> = include_dir!("$CARGO_MANIFEST_DIR/assets/pdfjs");
static PDF_VIEWER_HTML: &str = include_str!("../../assets/pdf-viewer.html");

/// Holds the currently open PDF file bytes, served under `pdf://localhost/book/<name>`.
static CURRENT_PDF: Lazy<Mutex<Option<(String, Vec<u8>)>>> = Lazy::new(|| Mutex::new(None));

#[derive(Debug, Clone, PartialEq)]
pub struct PdfDocument {
    pdf_url: String,
    pub title: Option<String>,
}

impl PdfDocument {
    pub fn open(path: &Path) -> anyhow::Result<Self> {
        let bytes = std::fs::read(path)?;
        let file_name = path
            .file_name()
            .and_then(|n| n.to_str())
            .ok_or_else(|| anyhow::anyhow!("PDF path has no valid file name"))?;
        let sanitized: String = file_name
            .chars()
            .map(|ch| match ch {
                '/' | '\\' | ':' | '\0' => '_',
                _ => ch,
            })
            .collect();
        let name = if sanitized.to_lowercase().ends_with(".pdf") {
            sanitized
        } else {
            format!("{sanitized}.pdf")
        };

        if let Ok(mut slot) = CURRENT_PDF.lock() {
            *slot = Some((name.clone(), bytes));
        }

        let encoded = utf8_percent_encode(&name, NON_ALPHANUMERIC).to_string();
        let pdf_url = format!("pdf://localhost/viewer.html?file=/book/{}", encoded);

        let title = path
            .file_stem()
            .and_then(|s| s.to_str())
            .map(|s| s.to_string());

        Ok(PdfDocument { pdf_url, title })
    }

    pub fn pdf_url(&self) -> &str {
        &self.pdf_url
    }
}

pub struct PdfResponse {
    pub status: u16,
    pub content_type: &'static str,
    pub body: Cow<'static, [u8]>,
}

/// Resolve a `pdf://` request to a response.
///
/// Layout:
///   `pdf://localhost/pdfjs/...`    → embedded PDFJS_DIR asset
///   `pdf://localhost/book/<name>`  → currently open PDF bytes
///   `pdf://localhost/viewer.html`  → embedded PDF viewer HTML
pub fn resolve_pdf_request(uri: &str) -> Option<PdfResponse> {
    let after_scheme = uri.strip_prefix("pdf://")?;
    let path_and_query = after_scheme.split_once('/').map(|(_, rest)| rest)?;
    let path = path_and_query
        .split(['?', '#'])
        .next()
        .unwrap_or(path_and_query);

    if path == "viewer.html" || path == "viewer.html/" {
        return Some(PdfResponse {
            status: 200,
            content_type: "text/html; charset=utf-8",
            body: Cow::Borrowed(PDF_VIEWER_HTML.as_bytes()),
        });
    }

    if let Some(rest) = path.strip_prefix("pdfjs/") {
        let safe = sanitize_request_path(rest);
        let safe_str = safe.to_str()?;
        let file = PDFJS_DIR.get_file(safe_str)?;
        let bytes = file.contents();
        return Some(PdfResponse {
            status: 200,
            content_type: mime_for_path(&safe),
            body: Cow::Borrowed(bytes),
        });
    }

    if let Some(rest) = path.strip_prefix("book/") {
        let requested_name = percent_decode_str(rest).decode_utf8().ok()?;
        let slot = CURRENT_PDF.lock().ok()?;
        let (name, bytes) = slot.as_ref()?;
        if requested_name == name.as_str() {
            let owned = bytes.clone();
            return Some(PdfResponse {
                status: 200,
                content_type: "application/pdf",
                body: Cow::Owned(owned),
            });
        }
    }

    None
}

fn sanitize_request_path(path: &str) -> PathBuf {
    path.split('/')
        .filter(|part| !part.is_empty() && *part != "." && *part != "..")
        .collect()
}

fn mime_for_path(path: &Path) -> &'static str {
    match path.extension().and_then(|ext| ext.to_str()).unwrap_or("") {
        "mjs" => "text/javascript; charset=utf-8",
        "js" => "text/javascript; charset=utf-8",
        "wasm" => "application/wasm",
        _ => "application/octet-stream",
    }
}

#[cfg(test)]
mod tests {
    use super::{PdfDocument, resolve_pdf_request};
    use std::path::Path;

    #[test]
    fn resolve_pdf_serves_viewer_html() {
        let resp = resolve_pdf_request("pdf://localhost/viewer.html").expect("viewer should resolve");
        assert_eq!(resp.status, 200);
        assert!(resp.content_type.starts_with("text/html"));
        let text = std::str::from_utf8(&resp.body).unwrap();
        assert!(text.contains("pdfjsLib"));
    }

    #[test]
    fn resolve_pdf_serves_pdfjs_module() {
        let resp = resolve_pdf_request("pdf://localhost/pdfjs/pdf.mjs").expect("pdf.mjs should resolve");
        assert_eq!(resp.status, 200);
        assert!(resp.content_type.contains("javascript"));
        assert!(!resp.body.is_empty());
    }

    #[test]
    fn resolve_pdf_serves_current_book_bytes() {
        // Reuse an existing fixture file for this test — the extension doesn't matter for the slot.
        let _doc = PdfDocument::open(Path::new("はじめてのプラトン 批判と変革の哲学.epub")).unwrap();
        let resp = resolve_pdf_request("pdf://localhost/book/%E3%81%AF%E3%81%97%E3%82%99%E3%82%81%E3%81%A6%E3%81%AE%E3%83%95%E3%82%9A%E3%83%A9%E3%83%88%E3%83%B3%20%E6%89%B9%E5%88%A4%E3%81%A8%E5%A4%89%E9%9D%A9%E3%81%AE%E5%93%B2%E5%AD%A6.epub")
            .expect("book should resolve");
        assert_eq!(resp.content_type, "application/pdf");
        assert!(!resp.body.is_empty());
    }
}
