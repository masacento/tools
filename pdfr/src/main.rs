use gpui::{
    App, Application, Bounds, Context, Image, ImageFormat, ImageSource, ObjectFit, Window,
    WindowBounds, WindowOptions, div, img, prelude::*, px, size,
};
use hayro::{RenderCache, RenderSettings};
use hayro::hayro_syntax::Pdf;
use std::sync::Arc;

struct PdfViewer {
    image_source: ImageSource,
}

impl Render for PdfViewer {
    fn render(&mut self, _window: &mut Window, _cx: &mut Context<Self>) -> impl IntoElement {
        div()
            .flex()
            .flex_col()
            .size_full()
            .items_center()
            .justify_center()
            .bg(gpui::rgb(0x2e2e2e))
            .child(
                img(self.image_source.clone())
                    .object_fit(ObjectFit::Contain)
                    .size_full(),
            )
    }
}

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let pdf_path = args.get(1).cloned().unwrap_or_else(|| {
        eprintln!("Usage: {} <pdf-file>", args[0]);
        std::process::exit(1);
    });

    let pdf_data = std::fs::read(&pdf_path).expect("Failed to read PDF file");
    let pdf = Pdf::new(pdf_data).expect("Failed to parse PDF");
    let pages = pdf.pages();
    let page = pages.iter().next().expect("PDF has no pages");

    let cache = RenderCache::new();
    let pixmap = hayro::render(
        &page,
        &cache,
        &Default::default(),
        &RenderSettings {
            x_scale: 2.0,
            y_scale: 2.0,
            ..Default::default()
        },
    );

    let width = pixmap.width() as u32;
    let height = pixmap.height() as u32;
    let rgba_data = pixmap.data_as_u8_slice();

    // PNG encode
    let dynamic_image = image::DynamicImage::ImageRgba8(
        image::RgbaImage::from_raw(width, height, rgba_data.to_vec())
            .expect("Invalid image dimensions"),
    );

    let mut png_bytes: Vec<u8> = Vec::new();
    dynamic_image
        .write_to(&mut std::io::Cursor::new(&mut png_bytes), image::ImageFormat::Png)
        .expect("Failed to encode PNG");

    let gpui_image = Image::from_bytes(ImageFormat::Png, png_bytes);
    let image_source = ImageSource::Image(Arc::new(gpui_image));

    Application::new().run(move |cx: &mut App| {
        let window_options = WindowOptions {
            window_bounds: Some(WindowBounds::Windowed(Bounds::centered(
                None,
                size(px(800.0), px(600.0)),
                cx,
            ))),
            ..Default::default()
        };

        let source = image_source.clone();
        cx.open_window(window_options, move |_, cx| {
            cx.new(move |_| PdfViewer {
                image_source: source.clone(),
            })
        })
        .unwrap();

        cx.activate(true);
    });
}
