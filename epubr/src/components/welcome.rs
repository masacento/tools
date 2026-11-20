use dioxus::prelude::*;
use std::path::PathBuf;

use crate::{Book, epub::EpubBook, pdf::PdfDocument};

#[component]
pub fn Welcome(on_open: EventHandler<Book>) -> Element {
    let open_file = move |_| {
        spawn(async move {
            let Some(handle) = rfd::AsyncFileDialog::new()
                .add_filter("EPUB", &["epub"])
                .add_filter("PDF", &["pdf"])
                .pick_file()
                .await
            else {
                return;
            };
            let path = PathBuf::from(handle.path());
            let lower = path
                .extension()
                .and_then(|e| e.to_str())
                .map(|e| e.to_lowercase());
            match lower.as_deref() {
                Some("epub") => match EpubBook::open(&path) {
                    Ok(book) => on_open.call(Book::Epub(std::sync::Arc::new(book))),
                    Err(e) => tracing::error!("Failed to open EPUB: {}", e),
                },
                Some("pdf") => match PdfDocument::open(&path) {
                    Ok(doc) => on_open.call(Book::Pdf(std::sync::Arc::new(doc))),
                    Err(e) => tracing::error!("Failed to open PDF: {}", e),
                },
                _ => tracing::warn!("Unsupported file type: {}", path.display()),
            }
        });
    };

    rsx! {
        div {
            class: "welcome",
            h1 { "epubr" }
            p { "Open an EPUB or PDF file to start reading." }
            button { onclick: open_file, "Open File" }
        }
    }
}
