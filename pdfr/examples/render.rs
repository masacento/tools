use hayro::{RenderCache, RenderSettings};
use hayro::hayro_syntax::Pdf;

fn main() {
    let pdf_path = std::env::args().nth(1).expect("Usage: cargo run --example render <pdf-file>");
    let out_path = std::env::args().nth(2).unwrap_or_else(|| "output.png".to_string());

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

    let dynamic_image = image::DynamicImage::ImageRgba8(
        image::RgbaImage::from_raw(width, height, rgba_data.to_vec())
            .expect("Invalid image dimensions"),
    );

    dynamic_image.save(&out_path).expect("Failed to save PNG");
    println!("Saved to {}", out_path);
}
