mod components;
mod epub;
mod pdf;
mod state;

use dioxus::html::HasFileData;
use dioxus::prelude::*;
use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex, OnceLock};
use std::time::Duration;

/// Inbox for files macOS hands the running process via NSApplicationDelegate's
/// `application:openFile(s):` (delivered by tao as `Event::Opened`). The
/// Dioxus VirtualDom can't see tao events directly, so we stash paths here and
/// drain them from a polling task in the App component.
static PENDING_OPENS: OnceLock<Mutex<Vec<PathBuf>>> = OnceLock::new();

fn pending_opens() -> &'static Mutex<Vec<PathBuf>> {
    PENDING_OPENS.get_or_init(|| Mutex::new(Vec::new()))
}

fn enqueue_open(path: PathBuf) {
    if let Ok(mut q) = pending_opens().lock() {
        q.push(path);
    }
}

fn drain_pending_opens() -> Vec<PathBuf> {
    pending_opens()
        .lock()
        .map(|mut q| std::mem::take(&mut *q))
        .unwrap_or_default()
}

use crate::components::{pdf_reader::PdfReader, reader::Reader, welcome::Welcome};
use crate::epub::EpubBook;
use crate::pdf::PdfDocument;
use crate::state::ReaderState;

const DEFAULT_BOOK: &str = "はじめてのプラトン 批判と変革の哲学.epub";

fn main() {
    tracing_subscriber::fmt::init();

    let css = include_str!("../assets/index.css");
    let head = format!(r#"<style>{}</style>"#, css);
    let cfg = dioxus::desktop::Config::new()
        .with_window(
            dioxus::desktop::WindowBuilder::new()
                .with_title("epubr")
                .with_inner_size(dioxus::desktop::LogicalSize::new(1024.0, 768.0)),
        )
        .with_custom_head(head)
        .with_custom_protocol("bibi", |_id, request| {
            // Without this, the iframe's `bibi://...` src would fall through to
            // dioxus-desktop's hardcoded `http(s)://` interceptor at
            // webview.rs:382 — which calls `webbrowser::open()` and pops the
            // URL into the system's default browser instead of loading it
            // inside our wry webview.
            use dioxus::desktop::wry::http::{
                Response,
                header::{ACCEPT_RANGES, CONTENT_LENGTH, CONTENT_RANGE, CONTENT_TYPE, RANGE},
            };
            let uri = request.uri().to_string();
            let range = request
                .headers()
                .get(RANGE)
                .and_then(|v| v.to_str().ok())
                .map(|s| s.to_string());
            match crate::epub::resolve_bibi_request(&uri, range.as_deref()) {
                Some(resp) => {
                    let mut builder = Response::builder()
                        .status(resp.status)
                        .header(CONTENT_TYPE, resp.content_type)
                        .header(ACCEPT_RANGES, "bytes")
                        .header(CONTENT_LENGTH, resp.body.len().to_string());
                    if let Some((start, end)) = resp.range {
                        builder = builder.header(
                            CONTENT_RANGE,
                            format!("bytes {}-{}/{}", start, end, resp.total_len),
                        );
                    }
                    builder.body(resp.body).unwrap()
                }
                None => Response::builder()
                    .status(404)
                    .body(std::borrow::Cow::Borrowed(&b"not found"[..]))
                    .unwrap(),
            }
        })
        .with_custom_protocol("pdf", |_id, request| {
            use dioxus::desktop::wry::http::Response;
            let uri = request.uri().to_string();
            match crate::pdf::resolve_pdf_request(&uri) {
                Some(resp) => Response::builder()
                    .status(resp.status)
                    .header("Content-Type", resp.content_type)
                    .body(resp.body)
                    .unwrap(),
                None => Response::builder()
                    .status(404)
                    .body(std::borrow::Cow::Borrowed(&b"not found"[..]))
                    .unwrap(),
            }
        })
        .with_custom_event_handler(|event, _target| {
            if let dioxus::desktop::tao::event::Event::Opened { urls } = event {
                for url in urls {
                    if let Ok(path) = url.to_file_path() {
                        enqueue_open(path);
                    }
                }
            }
        });

    dioxus::LaunchBuilder::desktop().with_cfg(cfg).launch(App);
}

/// Advance one logical page, crossing into the next spine item if we're
/// already on the last page of the current one.
pub fn page_forward(s: &mut ReaderState, total_spine: usize) {
    if s.current_page + 1 < s.pages_in_current_spine {
        s.current_page += 1;
    } else if s.current_spine + 1 < total_spine {
        s.current_spine += 1;
        s.current_page = 0;
        s.pages_in_current_spine = 0;
        // is_vertical gets refreshed by the iframe onload measurement;
        // leave it as-is until then so we don't flicker the key mapping.
    }
}

/// Step back one logical page, crossing into the previous spine item
/// from page 0.
pub fn page_back(s: &mut ReaderState) {
    if s.current_page > 0 {
        s.current_page -= 1;
    } else if s.current_spine > 0 {
        s.current_spine -= 1;
        s.current_page = 0;
        s.pages_in_current_spine = 0;
    }
}

#[derive(Debug, Clone, PartialEq)]
pub enum Book {
    Epub(Arc<EpubBook>),
    Pdf(Arc<PdfDocument>),
}

fn build_window_title(book: &Book) -> String {
    match book {
        Book::Epub(b) => b.title.as_deref().unwrap_or("Untitled").to_string(),
        Book::Pdf(d) => d.title.as_deref().unwrap_or("Untitled").to_string(),
    }
}

#[component]
fn App() -> Element {
    let initial_book = initial_book_path().and_then(open_book);
    let mut book = use_signal(move || initial_book.clone());
    use_context_provider(|| Signal::new(ReaderState::default()));

    // Drain `Event::Opened` deliveries (Finder "Open With" while running, or
    // a launch-time AppleEvent when macOS bypasses argv). The custom event
    // handler above only sees tao events, so we poll the shared queue here.
    use_future(move || async move {
        loop {
            let pending = drain_pending_opens();
            if let Some(path) = pending.into_iter().rev().find(|p| p.exists()) {
                open_path_into(book, path).await;
            }
            tokio::time::sleep(Duration::from_millis(150)).await;
        }
    });

    // Reflect the book title into the OS title bar.
    use_effect(move || {
        let binding = book.read();
        let title = match binding.as_ref() {
            Some(b) => build_window_title(b),
            None => "epubr".to_string(),
        };
        dioxus::desktop::window().window.set_title(&title);
    });

    rsx! {
        div {
            class: "app",
            // Allow dropping an .epub or .pdf anywhere in the window.
            ondragover: move |evt| {
                evt.prevent_default();
            },
            ondrop: move |evt| {
                evt.prevent_default();
                let files = evt.files();
                let Some(file) = files.into_iter().find(|f| {
                    let p = f.path();
                    is_epub_path(&p) || is_pdf_path(&p)
                }) else {
                    return;
                };
                let path = file.path();
                spawn(async move {
                    open_path_into(book, path).await;
                });
            },
            match book.read().as_ref() {
                Some(Book::Epub(b)) => rsx! { Reader { book: b.clone() } },
                Some(Book::Pdf(d)) => rsx! { PdfReader { doc: d.clone() } },
                None => rsx! {
                    Welcome {
                        on_open: move |b: Book| {
                            book.set(Some(b));
                        }
                    }
                },
            }
        }
    }
}

fn open_book(path: PathBuf) -> Option<Book> {
    if is_epub_path(&path) {
        match EpubBook::open(&path) {
            Ok(b) => Some(Book::Epub(Arc::new(b))),
            Err(e) => {
                tracing::error!("Failed to open EPUB {}: {}", path.display(), e);
                None
            }
        }
    } else if is_pdf_path(&path) {
        match PdfDocument::open(&path) {
            Ok(d) => Some(Book::Pdf(Arc::new(d))),
            Err(e) => {
                tracing::error!("Failed to open PDF {}: {}", path.display(), e);
                None
            }
        }
    } else {
        None
    }
}

fn initial_book_path() -> Option<PathBuf> {
    std::env::args()
        .nth(1)
        .map(PathBuf::from)
        .filter(|path| path.exists() && (is_epub_path(path) || is_pdf_path(path)))
        .or_else(|| {
            let path = PathBuf::from(DEFAULT_BOOK);
            (path.exists() && is_epub_path(&path)).then_some(path)
        })
}

async fn open_path_into(mut book: Signal<Option<Book>>, path: PathBuf) {
    if let Some(b) = open_book(path) {
        book.set(Some(b));
    }
}

fn is_epub_path(path: &Path) -> bool {
    path.extension()
        .and_then(|e| e.to_str())
        .map(|e| e.eq_ignore_ascii_case("epub"))
        .unwrap_or(false)
}

fn is_pdf_path(path: &Path) -> bool {
    path.extension()
        .and_then(|e| e.to_str())
        .map(|e| e.eq_ignore_ascii_case("pdf"))
        .unwrap_or(false)
}

#[cfg(test)]
mod tests {
    use super::{
        ReaderState, build_window_title, drain_pending_opens, enqueue_open, is_epub_path,
        is_pdf_path, page_back, page_forward,
    };
    use crate::epub::EpubBook;
    use std::path::{Path, PathBuf};

    // The `PENDING_OPENS` queue is process-global, so these tests must not
    // run concurrently or they'll see each other's writes.
    fn pending_lock() -> std::sync::MutexGuard<'static, ()> {
        static M: std::sync::Mutex<()> = std::sync::Mutex::new(());
        // Flush any leftovers from previous tests before locking semantics
        // start; we're already serialized once we hold this mutex.
        let g = M.lock().unwrap_or_else(|p| p.into_inner());
        let _ = drain_pending_opens();
        g
    }

    #[test]
    fn enqueue_then_drain_returns_paths_in_order() {
        let _guard = pending_lock();
        enqueue_open(PathBuf::from("/tmp/a.epub"));
        enqueue_open(PathBuf::from("/tmp/b.epub"));
        let drained = drain_pending_opens();
        assert_eq!(
            drained,
            vec![PathBuf::from("/tmp/a.epub"), PathBuf::from("/tmp/b.epub")]
        );
    }

    #[test]
    fn drain_clears_the_queue() {
        let _guard = pending_lock();
        enqueue_open(PathBuf::from("/tmp/x.epub"));
        let _ = drain_pending_opens();
        assert!(
            drain_pending_opens().is_empty(),
            "second drain must be empty"
        );
    }

    #[test]
    fn epub_extension_match_is_case_insensitive() {
        assert!(is_epub_path(Path::new("foo.epub")));
        assert!(is_epub_path(Path::new("/tmp/Book.EPUB")));
        assert!(is_epub_path(Path::new("a/b/c.Epub")));
        assert!(!is_epub_path(Path::new("foo.pdf")));
        assert!(!is_epub_path(Path::new("foo")));
        assert!(!is_epub_path(Path::new("foo.epub.zip")));
    }

    #[test]
    fn default_book_exists_for_auto_open() {
        let path = Path::new(super::DEFAULT_BOOK);
        assert!(path.exists(), "{} should exist", path.display());
        assert!(is_epub_path(path));
    }

    #[test]
    fn bibi_embedded_reader_autostarts() {
        let preset = std::fs::read_to_string("assets/bibi/presets/default.js").expect("preset");
        assert!(preset.contains(r#""autostart-embedded"            : "yes""#));
    }

    #[test]
    fn bibi_page_arrows_are_hidden() {
        let preset = std::fs::read_to_string("assets/bibi/presets/default.js").expect("preset");
        assert!(preset.contains(r#""use-arrows"                 : "no""#));
    }

    #[test]
    fn macos_info_plist_declares_epub_and_pdf_document_types() {
        // The .app bundle relies on CFBundleDocumentTypes to advertise file
        // support to Finder. Catching plist regressions here is much faster
        // than rebuilding the bundle and reseeding Launch Services.
        let plist = std::fs::read_to_string("macos/Info.plist").expect("Info.plist");
        assert!(plist.contains("<key>CFBundleDocumentTypes</key>"));
        // EPUB
        assert!(plist.contains("<string>org.idpf.epub-container</string>"));
        assert!(plist.contains("<string>application/epub+zip</string>"));
        assert!(plist.contains("<string>epub</string>"));
        // PDF
        assert!(plist.contains("<string>com.adobe.pdf</string>"));
        assert!(plist.contains("<string>application/pdf</string>"));
        assert!(plist.contains("<string>pdf</string>"));
        assert!(
            plist.contains("<key>CFBundleExecutable</key>")
                && plist.contains("<string>epubr</string>"),
            "executable name must match the binary the script copies in"
        );
    }

    #[test]
    fn title_is_book_title_only() {
        let book = EpubBook::test_with_title(Some("Example Book".to_string()));
        let title = build_window_title(&super::Book::Epub(std::sync::Arc::new(book)));
        assert_eq!(title, "Example Book");
        assert!(
            !title.contains(" — "),
            "section should not be included: {title}"
        );
    }

    #[test]
    fn pdf_extension_match_is_case_insensitive() {
        assert!(is_pdf_path(Path::new("foo.pdf")));
        assert!(is_pdf_path(Path::new("/tmp/Book.PDF")));
        assert!(is_pdf_path(Path::new("a/b/c.Pdf")));
        assert!(!is_pdf_path(Path::new("foo.epub")));
        assert!(!is_pdf_path(Path::new("foo")));
        assert!(!is_pdf_path(Path::new("foo.pdf.zip")));
    }

    #[test]
    fn page_forward_advances_within_spine() {
        let mut s = ReaderState {
            current_spine: 0,
            current_page: 1,
            pages_in_current_spine: 5,
            is_vertical: false,
        };
        page_forward(&mut s, 3);
        assert_eq!(s.current_spine, 0);
        assert_eq!(s.current_page, 2);
    }

    #[test]
    fn page_forward_crosses_into_next_spine_at_last_page() {
        let mut s = ReaderState {
            current_spine: 0,
            current_page: 4,
            pages_in_current_spine: 5,
            is_vertical: false,
        };
        page_forward(&mut s, 3);
        assert_eq!(s.current_spine, 1);
        assert_eq!(s.current_page, 0);
        // Force re-measurement on the new spine item.
        assert_eq!(s.pages_in_current_spine, 0);
    }

    #[test]
    fn page_forward_stops_at_book_end() {
        let mut s = ReaderState {
            current_spine: 2,
            current_page: 4,
            pages_in_current_spine: 5,
            is_vertical: false,
        };
        page_forward(&mut s, 3);
        assert_eq!(s.current_spine, 2);
        assert_eq!(s.current_page, 4, "should not advance past last page");
    }

    #[test]
    fn page_back_steps_within_spine() {
        let mut s = ReaderState {
            current_spine: 1,
            current_page: 3,
            pages_in_current_spine: 5,
            is_vertical: false,
        };
        page_back(&mut s);
        assert_eq!((s.current_spine, s.current_page), (1, 2));
    }

    #[test]
    fn page_back_crosses_into_previous_spine_from_page_zero() {
        let mut s = ReaderState {
            current_spine: 1,
            current_page: 0,
            pages_in_current_spine: 5,
            is_vertical: false,
        };
        page_back(&mut s);
        assert_eq!(s.current_spine, 0);
        assert_eq!(s.current_page, 0);
        assert_eq!(s.pages_in_current_spine, 0);
    }

    #[test]
    fn page_back_at_book_start_is_a_noop() {
        let mut s = ReaderState {
            current_spine: 0,
            current_page: 0,
            pages_in_current_spine: 5,
            is_vertical: true,
        };
        page_back(&mut s);
        assert_eq!((s.current_spine, s.current_page), (0, 0));
    }
}
