use std::{
    fs::{self, File},
    io::{Read, Seek, Write},
    path::{Path, PathBuf},
    process::Command as ProcessCommand,
};

use ab_glyph::{Font, FontArc, PxScale, ScaleFont, point};
use anyhow::{Context, Result, anyhow, bail};
use clap::{Parser, Subcommand, ValueEnum};
use image::{GrayImage, Luma, Rgba, RgbaImage, imageops};
use pdfium_render::prelude::PdfRenderConfig;
use quick_xml::{Reader, events::Event};
use zip::ZipArchive;

#[derive(Parser)]
#[command(
    version,
    about = "Basic EPUB/TXT/Markdown to vertical PNG renderer for xteink experiments"
)]
struct Cli {
    #[command(subcommand)]
    command: Command,
}

#[derive(Subcommand)]
enum Command {
    Inspect {
        #[arg(short, long)]
        input: PathBuf,
    },
    Render {
        #[arg(short, long)]
        input: PathBuf,
        #[arg(short, long)]
        output: PathBuf,
        #[arg(long, default_value = "x4")]
        profile: Profile,
        #[arg(long)]
        font: Option<PathBuf>,
        #[arg(long, default_value_t = 28.0)]
        font_size: f32,
        #[arg(long, default_value_t = 10.0)]
        line_gap: f32,
        #[arg(long, default_value = "8mm")]
        page_margin: String,
        #[arg(long)]
        page_margin_horizontal: Option<String>,
        #[arg(long)]
        page_margin_vertical: Option<String>,
        #[arg(long)]
        max_pages: Option<usize>,
        #[arg(long, default_value_t = 2)]
        progress_bar_thickness: u32,
    },
    VivliostyleRender {
        #[arg(short, long)]
        input: PathBuf,
        #[arg(short, long)]
        output: PathBuf,
        #[arg(long, default_value = "x4")]
        profile: Profile,
        #[arg(long)]
        max_pages: Option<usize>,
        #[arg(long)]
        bunx: Option<PathBuf>,
        #[arg(long)]
        chrome: Option<PathBuf>,
        #[arg(long)]
        keep_pdf: Option<PathBuf>,
        #[arg(long)]
        viv_size: Option<String>,
        #[arg(long)]
        font_size: Option<String>,
        #[arg(long)]
        line_height: Option<String>,
        #[arg(long, default_value = "0mm")]
        page_margin: String,
        #[arg(long)]
        page_margin_horizontal: Option<String>,
        #[arg(long)]
        page_margin_vertical: Option<String>,
        #[arg(long, default_value = "threshold")]
        dither: DitherMethod,
        #[arg(long, default_value_t = 180)]
        threshold: u8,
        #[arg(long, default_value_t = 2)]
        progress_bar_thickness: u32,
    },
    PdfRender {
        #[arg(short, long)]
        input: PathBuf,
        #[arg(short, long)]
        output: PathBuf,
        #[arg(long, default_value = "x4")]
        profile: Profile,
        #[arg(long)]
        max_pages: Option<usize>,
        #[arg(long, default_value = "threshold")]
        dither: DitherMethod,
        #[arg(long, default_value_t = 180)]
        threshold: u8,
        #[arg(long, default_value_t = 2)]
        progress_bar_thickness: u32,
    },
}

#[derive(Clone, Copy, ValueEnum)]
enum Profile {
    X3,
    X4,
}

#[derive(Clone, Copy, ValueEnum)]
enum DitherMethod {
    Threshold,
    Atkinson,
    FloydSteinberg,
    Bayer4,
}

impl Profile {
    fn page_size(self) -> (u32, u32) {
        match self {
            Self::X3 => (536, 960),
            Self::X4 => (480, 800),
        }
    }
}

#[derive(Debug)]
struct Book {
    title: Option<String>,
    chapters: Vec<Chapter>,
}

#[derive(Debug)]
struct Chapter {
    href: String,
    title: Option<String>,
    text: String,
}

fn main() -> Result<()> {
    let cli = Cli::parse();
    match cli.command {
        Command::Inspect { input } => {
            let book = read_input(&input)?;
            println!("title: {}", book.title.as_deref().unwrap_or("(unknown)"));
            println!("chapters: {}", book.chapters.len());
            for (idx, chapter) in book.chapters.iter().enumerate() {
                println!(
                    "{:>3}: {} ({} chars)",
                    idx + 1,
                    chapter.href,
                    chapter.text.chars().count()
                );
            }
        }
        Command::Render {
            input,
            output,
            profile,
            font,
            font_size,
            line_gap,
            page_margin,
            page_margin_horizontal,
            page_margin_vertical,
            max_pages,
            progress_bar_thickness,
        } => {
            let book = read_input(&input)?;
            let font = load_font(font.as_deref())?;
            fs::create_dir_all(&output)
                .with_context(|| format!("failed to create {}", output.display()))?;
            let options = RenderOptions {
                page_size: profile.page_size(),
                font_size,
                line_gap,
                margins: parse_page_margins_px(
                    &page_margin,
                    page_margin_horizontal.as_deref(),
                    page_margin_vertical.as_deref(),
                )?,
                max_pages,
            };
            let pages = render_book(&book, &font, &output, options)?;
            println!("rendered {pages} page(s) to {}", output.display());
            let xtc_path = xtc_output_path(&output);
            write_xtc_from_png_dir(&output, &xtc_path, progress_bar_thickness, true)?;
            println!("wrote {}", xtc_path.display());
        }
        Command::VivliostyleRender {
            input,
            output,
            profile,
            max_pages,
            bunx,
            chrome,
            keep_pdf,
            viv_size,
            font_size,
            line_height,
            page_margin,
            page_margin_horizontal,
            page_margin_vertical,
            dither,
            threshold,
            progress_bar_thickness,
        } => {
            fs::create_dir_all(&output)
                .with_context(|| format!("failed to create {}", output.display()))?;
            let options = VivliostyleOptions {
                page_size: profile.page_size(),
                max_pages,
                bunx,
                chrome,
                keep_pdf,
                viv_size,
                font_size,
                line_height,
                page_margin: parse_page_margins_css(
                    &page_margin,
                    page_margin_horizontal.as_deref(),
                    page_margin_vertical.as_deref(),
                )?,
                dither,
                threshold,
            };
            let pages = render_with_vivliostyle(&input, &output, options)?;
            println!("rendered {pages} page(s) to {}", output.display());
            let xtc_path = xtc_output_path(&output);
            write_xtc_from_png_dir(&output, &xtc_path, progress_bar_thickness, true)?;
            println!("wrote {}", xtc_path.display());
        }
        Command::PdfRender {
            input,
            output,
            profile,
            max_pages,
            dither,
            threshold,
            progress_bar_thickness,
        } => {
            fs::create_dir_all(&output)
                .with_context(|| format!("failed to create {}", output.display()))?;
            let pages = rasterize_pdf(
                &input,
                &output,
                profile.page_size(),
                max_pages,
                dither,
                threshold,
            )?;
            println!("rendered {pages} page(s) to {}", output.display());
            let xtc_path = xtc_output_path(&output);
            write_xtc_from_png_dir(&output, &xtc_path, progress_bar_thickness, true)?;
            println!("wrote {}", xtc_path.display());
        }
    }
    Ok(())
}

struct XtgPage {
    width: u16,
    height: u16,
    bytes: Vec<u8>,
}

fn xtc_output_path(output_dir: &Path) -> PathBuf {
    output_dir.with_extension("xtc")
}

fn write_xtc_from_png_dir(
    input_dir: &Path,
    output_file: &Path,
    progress_bar_thickness: u32,
    vertical: bool,
) -> Result<usize> {
    let png_paths = sorted_png_paths(input_dir)?;
    if png_paths.is_empty() {
        bail!("no PNG files found in {}", input_dir.display());
    }
    if png_paths.len() > u16::MAX as usize {
        bail!("too many pages for XTC: {}", png_paths.len());
    }

    let total_pages = png_paths.len();
    let mut pages = Vec::with_capacity(total_pages);
    for (index, path) in png_paths.iter().enumerate() {
        pages.push(encode_png_as_xtg(
            path,
            index,
            total_pages,
            progress_bar_thickness,
            vertical,
        )?);
    }

    if let Some(parent) = output_file.parent().filter(|p| !p.as_os_str().is_empty()) {
        fs::create_dir_all(parent)
            .with_context(|| format!("failed to create {}", parent.display()))?;
    }

    let header_size = 56u64;
    let index_offset = header_size;
    let data_offset = index_offset + pages.len() as u64 * 16;
    let mut data_cursor = data_offset;

    let mut file = File::create(output_file)
        .with_context(|| format!("failed to create {}", output_file.display()))?;

    let read_direction = if vertical { 1u8 } else { 0u8 };
    file.write_all(b"XTC\0")?;
    file.write_all(&0x0100u16.to_le_bytes())?;
    file.write_all(&(pages.len() as u16).to_le_bytes())?;
    file.write_all(&[read_direction, 0, 0, 0])?;
    file.write_all(&1u32.to_le_bytes())?;
    file.write_all(&0u64.to_le_bytes())?;
    file.write_all(&index_offset.to_le_bytes())?;
    file.write_all(&data_offset.to_le_bytes())?;
    file.write_all(&0u64.to_le_bytes())?;
    file.write_all(&0u64.to_le_bytes())?;

    for page in &pages {
        let page_size = page.bytes.len() as u32;
        file.write_all(&data_cursor.to_le_bytes())?;
        file.write_all(&page_size.to_le_bytes())?;
        file.write_all(&page.width.to_le_bytes())?;
        file.write_all(&page.height.to_le_bytes())?;
        data_cursor += page.bytes.len() as u64;
    }

    for page in &pages {
        file.write_all(&page.bytes)?;
    }

    Ok(pages.len())
}

fn draw_progress_bar(
    image: &mut GrayImage,
    page_index: usize,
    total_pages: usize,
    thickness: u32,
    vertical: bool,
) {
    let (width, height) = image.dimensions();
    let bar_height = thickness.min(height);
    if bar_height == 0 {
        return;
    }
    let bar_y = height.saturating_sub(bar_height);
    let progress_width = ((page_index as f32 / total_pages as f32) * width as f32).round() as u32;

    const PERIOD: u32 = 6;
    const BLACK: u32 = 2;

    for y in bar_y..height {
        for x in 0..width {
            let in_bar = if vertical {
                x >= width.saturating_sub(progress_width)
            } else {
                x < progress_width
            };
            let in_dot = x % PERIOD < BLACK;
            if in_bar && in_dot {
                image.put_pixel(x, y, Luma([0]));
            }
        }
    }
}

fn sorted_png_paths(input_dir: &Path) -> Result<Vec<PathBuf>> {
    let mut paths = Vec::new();
    for entry in fs::read_dir(input_dir)
        .with_context(|| format!("failed to read {}", input_dir.display()))?
    {
        let path = entry?.path();
        let is_png = path
            .extension()
            .and_then(|ext| ext.to_str())
            .is_some_and(|ext| ext.eq_ignore_ascii_case("png"));
        if is_png {
            paths.push(path);
        }
    }
    paths.sort();
    Ok(paths)
}

fn encode_png_as_xtg(
    path: &Path,
    page_index: usize,
    total_pages: usize,
    progress_bar_thickness: u32,
    vertical: bool,
) -> Result<XtgPage> {
    let mut image = image::open(path)
        .with_context(|| format!("failed to open {}", path.display()))?
        .into_luma8();

    if progress_bar_thickness > 0 && total_pages > 0 {
        draw_progress_bar(
            &mut image,
            page_index + 1,
            total_pages,
            progress_bar_thickness,
            vertical,
        );
    }
    let (width, height) = image.dimensions();
    let width_u16 =
        u16::try_from(width).with_context(|| format!("{} width exceeds u16", path.display()))?;
    let height_u16 =
        u16::try_from(height).with_context(|| format!("{} height exceeds u16", path.display()))?;
    let row_bytes = width.div_ceil(8) as usize;
    let data_size = row_bytes
        .checked_mul(height as usize)
        .ok_or_else(|| anyhow!("{} image data is too large", path.display()))?;

    let mut bytes = Vec::with_capacity(22 + data_size);
    bytes.extend_from_slice(b"XTG\0");
    bytes.extend_from_slice(&width_u16.to_le_bytes());
    bytes.extend_from_slice(&height_u16.to_le_bytes());
    bytes.push(0);
    bytes.push(0);
    bytes.extend_from_slice(&(data_size as u32).to_le_bytes());
    bytes.extend_from_slice(&[0; 8]);

    let mut data = vec![0u8; data_size];
    for y in 0..height {
        let row_start = y as usize * row_bytes;
        for x in 0..width {
            if image.get_pixel(x, y)[0] >= 128 {
                data[row_start + (x / 8) as usize] |= 0x80 >> (x % 8);
            }
        }
    }
    bytes.extend_from_slice(&data);

    Ok(XtgPage {
        width: width_u16,
        height: height_u16,
        bytes,
    })
}

fn parse_page_margins_px(
    base: &str,
    horizontal: Option<&str>,
    vertical: Option<&str>,
) -> Result<PageMarginsPx> {
    Ok(PageMarginsPx {
        horizontal: parse_page_margin_px(horizontal.unwrap_or(base))?,
        vertical: parse_page_margin_px(vertical.unwrap_or(base))?,
    })
}

fn parse_page_margin_px(input: &str) -> Result<u32> {
    let margin = parse_page_margin(input)?;
    Ok(match margin.unit {
        PageMarginUnit::Mm => (margin.value * 96.0 / 25.4).round() as u32,
        PageMarginUnit::Px => margin.value.round() as u32,
    })
}

fn parse_page_margins_css(
    base: &str,
    horizontal: Option<&str>,
    vertical: Option<&str>,
) -> Result<String> {
    let horizontal = parse_page_margin_css(horizontal.unwrap_or(base))?;
    let vertical = parse_page_margin_css(vertical.unwrap_or(base))?;
    Ok(format!("{vertical} {horizontal}"))
}

fn parse_page_margin_css(input: &str) -> Result<String> {
    let margin = parse_page_margin(input)?;
    Ok(match margin.unit {
        PageMarginUnit::Mm => format_trimmed_number(margin.value, "mm"),
        PageMarginUnit::Px => format_trimmed_number(margin.value, "px"),
    })
}

struct PageMargin {
    value: f32,
    unit: PageMarginUnit,
}

enum PageMarginUnit {
    Mm,
    Px,
}

fn parse_page_margin(input: &str) -> Result<PageMargin> {
    let input = input.trim();
    let (number, unit) = if let Some(number) = input.strip_suffix("mm") {
        (number.trim(), PageMarginUnit::Mm)
    } else if let Some(number) = input.strip_suffix("px") {
        (number.trim(), PageMarginUnit::Px)
    } else {
        bail!("page margin must include a unit, for example 8mm or 30px");
    };
    let value: f32 = number
        .parse()
        .with_context(|| format!("invalid page margin: {input}"))?;
    if !value.is_finite() || value < 0.0 {
        bail!("page margin must be a non-negative finite value: {input}");
    }
    Ok(PageMargin { value, unit })
}

fn format_trimmed_number(value: f32, unit: &str) -> String {
    let mut number = format!("{value:.3}");
    while number.contains('.') && number.ends_with('0') {
        number.pop();
    }
    if number.ends_with('.') {
        number.pop();
    }
    format!("{number}{unit}")
}

struct PageMarginsPx {
    horizontal: u32,
    vertical: u32,
}

struct VivliostyleOptions {
    page_size: (u32, u32),
    max_pages: Option<usize>,
    bunx: Option<PathBuf>,
    chrome: Option<PathBuf>,
    keep_pdf: Option<PathBuf>,
    viv_size: Option<String>,
    font_size: Option<String>,
    line_height: Option<String>,
    page_margin: String,
    dither: DitherMethod,
    threshold: u8,
}

fn render_with_vivliostyle(
    input: &Path,
    output: &Path,
    options: VivliostyleOptions,
) -> Result<usize> {
    let temp = tempfile::tempdir().context("failed to create temporary directory")?;
    let pdf_path = temp.path().join("vivliostyle.pdf");
    build_vivliostyle_pdf(input, &pdf_path, &options)?;

    if let Some(keep_pdf) = options.keep_pdf.as_ref() {
        if let Some(parent) = keep_pdf.parent().filter(|p| !p.as_os_str().is_empty()) {
            fs::create_dir_all(parent)
                .with_context(|| format!("failed to create {}", parent.display()))?;
        }
        fs::copy(&pdf_path, keep_pdf)
            .with_context(|| format!("failed to copy PDF to {}", keep_pdf.display()))?;
    }

    rasterize_pdf(
        &pdf_path,
        output,
        options.page_size,
        options.max_pages,
        options.dither,
        options.threshold,
    )
}

fn build_vivliostyle_pdf(
    input: &Path,
    pdf_path: &Path,
    options: &VivliostyleOptions,
) -> Result<()> {
    let bunx = options
        .bunx
        .clone()
        .or_else(find_bunx)
        .ok_or_else(|| anyhow!("bunx not found; pass --bunx /path/to/bunx"))?;
    let chrome = options
        .chrome
        .clone()
        .or_else(find_chrome)
        .ok_or_else(|| anyhow!("Chrome not found; pass --chrome /path/to/Google Chrome"))?;
    let size = options
        .viv_size
        .clone()
        .unwrap_or_else(|| vivliostyle_page_size_mm(options.page_size));

    let status = ProcessCommand::new(&bunx)
        .arg("--bun")
        .arg("@vivliostyle/cli")
        .arg("build")
        .arg(input)
        .arg("-o")
        .arg(pdf_path)
        .arg("-s")
        .arg(size)
        .arg("--reading-progression")
        .arg("rtl")
        .arg("--css")
        .arg(vivliostyle_user_css(options))
        .arg("--executable-browser")
        .arg(chrome)
        .arg("--timeout")
        .arg("300")
        .status()
        .with_context(|| format!("failed to launch {}", bunx.display()))?;

    if !status.success() {
        bail!("Vivliostyle failed with status {status}");
    }
    Ok(())
}

fn vivliostyle_user_css(options: &VivliostyleOptions) -> String {
    let mut css = format!(
        "@page{{margin:{margin};}}\
         html,body{{margin:0;padding:0;background:white;color:black;}}\
         a,a:visited{{color:inherit;text-decoration:none;}}",
        margin = options.page_margin
    );

    if options.font_size.is_some() || options.line_height.is_some() {
        css.push_str("html,body{");
        if let Some(font_size) = options.font_size.as_ref() {
            css.push_str("font-size:");
            css.push_str(font_size);
            css.push(';');
        }
        if let Some(line_height) = options.line_height.as_ref() {
            css.push_str("line-height:");
            css.push_str(line_height);
            css.push(';');
        }
        css.push('}');
    }

    css
}

fn rasterize_pdf(
    pdf_path: &Path,
    output: &Path,
    page_size: (u32, u32),
    max_pages: Option<usize>,
    dither: DitherMethod,
    threshold: u8,
) -> Result<usize> {
    let pdfium = pdfium_auto::bind_pdfium_silent().context("failed to bind PDFium")?;
    let document = pdfium
        .load_pdf_from_file(pdf_path, None)
        .with_context(|| format!("failed to load {}", pdf_path.display()))?;
    let render_config = PdfRenderConfig::new().set_target_width(page_size.0 as i32);

    let mut rendered = 0usize;
    for (index, page) in document.pages().iter().enumerate() {
        if max_pages.is_some_and(|limit| rendered >= limit) {
            break;
        }
        let path = output.join(format!("page_{:04}.png", index + 1));
        let rendered_page = page
            .render_with_config(&render_config)?
            .as_image()
            .into_rgba8();
        let image = fit_to_page(rendered_page, page_size);
        let image = binarize_rgba(image, dither, threshold);
        image
            .save_with_format(&path, image::ImageFormat::Png)
            .with_context(|| format!("failed to save {}", path.display()))?;
        rendered += 1;
    }
    Ok(rendered)
}

fn fit_to_page(source: RgbaImage, page_size: (u32, u32)) -> RgbaImage {
    let (page_width, page_height) = page_size;
    let (source_width, source_height) = source.dimensions();
    let scale = (page_width as f32 / source_width as f32)
        .min(page_height as f32 / source_height as f32)
        .min(1.0);
    let target_width = (source_width as f32 * scale).round().max(1.0) as u32;
    let target_height = (source_height as f32 * scale).round().max(1.0) as u32;
    let fitted = if target_width == source_width && target_height == source_height {
        source
    } else {
        imageops::resize(
            &source,
            target_width,
            target_height,
            imageops::FilterType::Lanczos3,
        )
    };

    let mut canvas = RgbaImage::from_pixel(page_width, page_height, Rgba([255, 255, 255, 255]));
    let x = page_width.saturating_sub(fitted.width()) as i64;
    imageops::overlay(&mut canvas, &fitted, x, 0);
    canvas
}

fn binarize_rgba(source: RgbaImage, method: DitherMethod, threshold: u8) -> GrayImage {
    let gray = rgba_to_gray(source);
    match method {
        DitherMethod::Threshold => threshold_1bit(&gray, threshold),
        DitherMethod::Atkinson => error_diffusion_1bit(&gray, threshold, &ATKINSON_KERNEL, 8.0),
        DitherMethod::FloydSteinberg => {
            error_diffusion_1bit(&gray, threshold, &FLOYD_STEINBERG_KERNEL, 16.0)
        }
        DitherMethod::Bayer4 => bayer4_1bit(&gray),
    }
}

fn rgba_to_gray(source: RgbaImage) -> GrayImage {
    let mut gray = GrayImage::new(source.width(), source.height());
    for (x, y, pixel) in source.enumerate_pixels() {
        let [r, g, b, a] = pixel.0;
        let alpha = a as f32 / 255.0;
        let composited_r = r as f32 * alpha + 255.0 * (1.0 - alpha);
        let composited_g = g as f32 * alpha + 255.0 * (1.0 - alpha);
        let composited_b = b as f32 * alpha + 255.0 * (1.0 - alpha);
        let luma = 0.2126 * composited_r + 0.7152 * composited_g + 0.0722 * composited_b;
        gray.put_pixel(x, y, Luma([luma.round().clamp(0.0, 255.0) as u8]));
    }
    gray
}

fn threshold_1bit(source: &GrayImage, threshold: u8) -> GrayImage {
    let mut out = GrayImage::new(source.width(), source.height());
    for (x, y, pixel) in source.enumerate_pixels() {
        out.put_pixel(x, y, Luma([if pixel[0] < threshold { 0 } else { 255 }]));
    }
    out
}

const FLOYD_STEINBERG_KERNEL: [(i32, i32, f32); 4] =
    [(1, 0, 7.0), (-1, 1, 3.0), (0, 1, 5.0), (1, 1, 1.0)];

const ATKINSON_KERNEL: [(i32, i32, f32); 6] = [
    (1, 0, 1.0),
    (2, 0, 1.0),
    (-1, 1, 1.0),
    (0, 1, 1.0),
    (1, 1, 1.0),
    (0, 2, 1.0),
];

fn error_diffusion_1bit(
    source: &GrayImage,
    threshold: u8,
    kernel: &[(i32, i32, f32)],
    divisor: f32,
) -> GrayImage {
    let width = source.width() as i32;
    let height = source.height() as i32;
    let mut work: Vec<f32> = source.pixels().map(|p| p[0] as f32).collect();
    let mut out = GrayImage::new(source.width(), source.height());

    for y in 0..height {
        for x in 0..width {
            let idx = (y * width + x) as usize;
            let old = work[idx].clamp(0.0, 255.0);
            let new = if old < threshold as f32 { 0.0 } else { 255.0 };
            out.put_pixel(x as u32, y as u32, Luma([new as u8]));
            let error = old - new;

            for (dx, dy, weight) in kernel {
                let nx = x + dx;
                let ny = y + dy;
                if nx >= 0 && nx < width && ny >= 0 && ny < height {
                    let nidx = (ny * width + nx) as usize;
                    work[nidx] += error * (*weight / divisor);
                }
            }
        }
    }

    out
}

fn bayer4_1bit(source: &GrayImage) -> GrayImage {
    const BAYER4: [[u8; 4]; 4] = [[0, 8, 2, 10], [12, 4, 14, 6], [3, 11, 1, 9], [15, 7, 13, 5]];

    let mut out = GrayImage::new(source.width(), source.height());
    for (x, y, pixel) in source.enumerate_pixels() {
        let threshold = ((BAYER4[(y % 4) as usize][(x % 4) as usize] as u16 + 1) * 16) as u8;
        out.put_pixel(x, y, Luma([if pixel[0] < threshold { 0 } else { 255 }]));
    }
    out
}

fn vivliostyle_page_size_mm(size: (u32, u32)) -> String {
    let px_to_mm = 25.4 / 96.0;
    format!(
        "{:.2}mm,{:.2}mm",
        size.0 as f64 * px_to_mm,
        size.1 as f64 * px_to_mm
    )
}

fn find_bunx() -> Option<PathBuf> {
    [
        std::env::var_os("BUNX_PATH").map(PathBuf::from),
        std::env::var_os("HOME").map(|home| PathBuf::from(home).join(".bun/bin/bunx")),
        find_on_path("bunx"),
        find_on_path("bun"),
    ]
    .into_iter()
    .flatten()
    .find(|path| path.exists())
}

fn find_chrome() -> Option<PathBuf> {
    [
        std::env::var_os("CHROME_PATH").map(PathBuf::from),
        Some(PathBuf::from(
            "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
        )),
        Some(PathBuf::from(
            "/Applications/Chromium.app/Contents/MacOS/Chromium",
        )),
        find_on_path("google-chrome"),
        find_on_path("chromium"),
        find_on_path("chrome"),
    ]
    .into_iter()
    .flatten()
    .find(|path| path.exists())
}

fn find_on_path(binary: &str) -> Option<PathBuf> {
    std::env::var_os("PATH").and_then(|paths| {
        std::env::split_paths(&paths)
            .map(|path| path.join(binary))
            .find(|path| path.exists())
    })
}

fn read_input(path: &Path) -> Result<Book> {
    match path
        .extension()
        .and_then(|ext| ext.to_str())
        .map(str::to_ascii_lowercase)
    {
        Some(ext) if ext == "epub" => read_epub(path),
        Some(ext) if ext == "txt" || ext == "md" || ext == "markdown" => {
            let text = fs::read_to_string(path)
                .with_context(|| format!("failed to read {}", path.display()))?;
            Ok(Book {
                title: path.file_stem().map(|s| s.to_string_lossy().into_owned()),
                chapters: vec![Chapter {
                    href: path.to_string_lossy().into_owned(),
                    title: None,
                    text,
                }],
            })
        }
        _ => bail!("unsupported input type: {}", path.display()),
    }
}

fn read_epub(path: &Path) -> Result<Book> {
    let file = File::open(path).with_context(|| format!("failed to open {}", path.display()))?;
    let mut zip = ZipArchive::new(file).context("failed to read EPUB zip")?;
    let container = read_zip_text(&mut zip, "META-INF/container.xml")?;
    let opf_path = parse_container_rootfile(&container)?;
    let opf = read_zip_text(&mut zip, &opf_path)?;
    let package = parse_opf(&opf, &opf_path)?;

    let mut chapters = Vec::new();
    for href in package.spine_hrefs {
        let chapter_path = resolve_zip_path(parent_path(&opf_path), &href);
        let xhtml = read_zip_text(&mut zip, &chapter_path)
            .with_context(|| format!("failed to read spine item {chapter_path}"))?;
        let (title, text) = extract_xhtml_text(&xhtml)?;
        chapters.push(Chapter {
            href: chapter_path,
            title,
            text,
        });
    }

    Ok(Book {
        title: package.title,
        chapters,
    })
}

fn read_zip_text<R: Read + Seek>(zip: &mut ZipArchive<R>, path: &str) -> Result<String> {
    let mut file = zip
        .by_name(path)
        .with_context(|| format!("missing EPUB entry {path}"))?;
    let mut text = String::new();
    file.read_to_string(&mut text)
        .with_context(|| format!("EPUB entry is not UTF-8 text: {path}"))?;
    Ok(text)
}

fn parse_container_rootfile(xml: &str) -> Result<String> {
    let doc = roxmltree::Document::parse(xml).context("invalid container.xml")?;
    doc.descendants()
        .find(|node| node.has_tag_name("rootfile"))
        .and_then(|node| node.attribute("full-path"))
        .map(str::to_owned)
        .ok_or_else(|| anyhow!("container.xml has no rootfile full-path"))
}

struct OpfPackage {
    title: Option<String>,
    spine_hrefs: Vec<String>,
}

fn parse_opf(xml: &str, opf_path: &str) -> Result<OpfPackage> {
    let doc = roxmltree::Document::parse(xml).context("invalid OPF package")?;
    let title = doc
        .descendants()
        .find(|node| node.tag_name().name() == "title")
        .and_then(|node| node.text())
        .map(|s| s.trim().to_owned())
        .filter(|s| !s.is_empty());

    let mut manifest = std::collections::HashMap::new();
    for item in doc.descendants().filter(|node| node.has_tag_name("item")) {
        if let (Some(id), Some(href)) = (item.attribute("id"), item.attribute("href")) {
            manifest.insert(id.to_owned(), href.to_owned());
        }
    }

    let mut spine_hrefs = Vec::new();
    for itemref in doc
        .descendants()
        .filter(|node| node.has_tag_name("itemref"))
    {
        let Some(idref) = itemref.attribute("idref") else {
            continue;
        };
        let Some(href) = manifest.get(idref) else {
            bail!("{opf_path}: spine itemref {idref:?} has no manifest item");
        };
        spine_hrefs.push(href.clone());
    }

    if spine_hrefs.is_empty() {
        bail!("{opf_path}: OPF spine is empty");
    }

    Ok(OpfPackage { title, spine_hrefs })
}

fn extract_xhtml_text(xml: &str) -> Result<(Option<String>, String)> {
    let mut reader = Reader::from_str(xml);
    reader.config_mut().trim_text(true);
    let mut text = String::new();
    let mut title = None;
    let mut in_body = false;
    let mut in_title = false;
    let mut skip_depth = 0usize;

    loop {
        match reader.read_event() {
            Ok(Event::Start(e)) => {
                let name = String::from_utf8_lossy(e.local_name().as_ref()).to_ascii_lowercase();
                match name.as_str() {
                    "body" => in_body = true,
                    "title" => in_title = true,
                    "script" | "style" | "svg" => skip_depth += 1,
                    "p" | "div" | "section" | "article" | "h1" | "h2" | "h3" | "h4" | "h5"
                    | "h6" => push_break(&mut text),
                    "br" => text.push('\n'),
                    "rt" | "rp" => skip_depth += 1,
                    _ => {}
                }
            }
            Ok(Event::Empty(e)) => {
                let name = String::from_utf8_lossy(e.local_name().as_ref()).to_ascii_lowercase();
                if name == "br" {
                    text.push('\n');
                }
            }
            Ok(Event::End(e)) => {
                let name = String::from_utf8_lossy(e.local_name().as_ref()).to_ascii_lowercase();
                match name.as_str() {
                    "body" => in_body = false,
                    "title" => in_title = false,
                    "script" | "style" | "svg" | "rt" | "rp" if skip_depth > 0 => skip_depth -= 1,
                    "p" | "div" | "section" | "article" | "h1" | "h2" | "h3" | "h4" | "h5"
                    | "h6" => push_break(&mut text),
                    _ => {}
                }
            }
            Ok(Event::Text(e)) => {
                let s = e.decode()?.into_owned();
                if in_title {
                    title = Some(s.trim().to_owned()).filter(|s| !s.is_empty());
                } else if in_body && skip_depth == 0 {
                    push_text(&mut text, &s);
                }
            }
            Ok(Event::CData(e)) => {
                if in_body && skip_depth == 0 {
                    push_text(&mut text, &String::from_utf8_lossy(&e));
                }
            }
            Ok(Event::Eof) => break,
            Err(err) => return Err(err).context("failed to parse XHTML"),
            _ => {}
        }
    }

    Ok((title, normalize_text(&text)))
}

fn push_text(out: &mut String, input: &str) {
    let compact = input.split_whitespace().collect::<Vec<_>>().join(" ");
    if compact.is_empty() {
        return;
    }
    if needs_word_space(out.chars().last(), compact.chars().next()) {
        out.push(' ');
    }
    out.push_str(&compact);
}

fn needs_word_space(left: Option<char>, right: Option<char>) -> bool {
    let Some(left) = left else {
        return false;
    };
    let Some(right) = right else {
        return false;
    };
    !left.is_whitespace() && left.is_ascii_alphanumeric() && right.is_ascii_alphanumeric()
}

fn push_break(out: &mut String) {
    while out.ends_with(' ') {
        out.pop();
    }
    if !out.ends_with("\n\n") {
        if !out.ends_with('\n') {
            out.push('\n');
        }
        out.push('\n');
    }
}

fn normalize_text(input: &str) -> String {
    input
        .lines()
        .map(str::trim)
        .collect::<Vec<_>>()
        .join("\n")
        .replace("\n\n\n", "\n\n")
        .trim()
        .to_owned()
}

fn parent_path(path: &str) -> &str {
    path.rsplit_once('/').map_or("", |(parent, _)| parent)
}

fn resolve_zip_path(base: &str, href: &str) -> String {
    let mut parts = Vec::new();
    if !base.is_empty() {
        parts.extend(base.split('/'));
    }
    for part in href.split('/') {
        match part {
            "" | "." => {}
            ".." => {
                parts.pop();
            }
            _ => parts.push(part),
        }
    }
    parts.join("/")
}

fn load_font(path: Option<&Path>) -> Result<FontArc> {
    let candidates = path
        .map(|path| vec![path.to_path_buf()])
        .unwrap_or_else(default_font_candidates);
    for candidate in &candidates {
        if candidate.exists() {
            let bytes = fs::read(candidate)
                .with_context(|| format!("failed to read font {}", candidate.display()))?;
            return FontArc::try_from_vec(bytes)
                .map_err(|_| anyhow!("failed to parse font {}", candidate.display()));
        }
    }
    bail!(
        "font not found; pass --font /path/to/NotoSerifCJKjp-Regular.otf or another Japanese font"
    )
}

fn default_font_candidates() -> Vec<PathBuf> {
    [
        "/System/Library/Fonts/ヒラギノ角ゴシック W3.ttc",
        "/System/Library/Fonts/ヒラギノ明朝 ProN.ttc",
        "/Library/Fonts/NotoSerifCJKjp-Regular.otf",
        "/Library/Fonts/NotoSansCJKjp-Regular.otf",
        "/usr/share/fonts/opentype/noto/NotoSerifCJK-Regular.ttc",
        "/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
        "C:/Windows/Fonts/YuMincho.ttc",
        "C:/Windows/Fonts/YuGothM.ttc",
    ]
    .into_iter()
    .map(PathBuf::from)
    .collect()
}

struct RenderOptions {
    page_size: (u32, u32),
    font_size: f32,
    line_gap: f32,
    margins: PageMarginsPx,
    max_pages: Option<usize>,
}

fn render_book(
    book: &Book,
    font: &FontArc,
    output: &Path,
    options: RenderOptions,
) -> Result<usize> {
    let mut page = PageRenderer::new(font, output.to_path_buf(), options);
    for chapter in &book.chapters {
        if let Some(title) = chapter.title.as_ref().filter(|s| !s.is_empty()) {
            page.push_text(title);
            page.push_paragraph_break();
        }
        page.push_text(&chapter.text);
        page.push_paragraph_break();
    }
    page.flush()
}

struct PageRenderer<'a> {
    font: &'a FontArc,
    output: PathBuf,
    options: RenderOptions,
    image: GrayImage,
    page_index: usize,
    column_x: i32,
    y: i32,
    rendered: usize,
    stopped: bool,
}

impl<'a> PageRenderer<'a> {
    fn new(font: &'a FontArc, output: PathBuf, options: RenderOptions) -> Self {
        let image = blank_page(options.page_size);
        let column_x = options.page_size.0 as i32
            - options.margins.horizontal as i32
            - options.font_size as i32;
        let y = options.margins.vertical as i32;
        Self {
            font,
            output,
            options,
            image,
            page_index: 1,
            column_x,
            y,
            rendered: 0,
            stopped: false,
        }
    }

    fn push_text(&mut self, text: &str) {
        if self.stopped {
            return;
        }
        for ch in text.chars() {
            match ch {
                '\r' => {}
                '\n' => self.new_column(),
                c if c.is_whitespace() => self.advance_cell(),
                c => self.draw_char(c),
            }
            if self.stopped {
                return;
            }
        }
    }

    fn push_paragraph_break(&mut self) {
        self.new_column();
    }

    fn draw_char(&mut self, ch: char) {
        if self.y + self.options.font_size as i32 >= self.bottom() {
            self.new_column();
        }
        let rotate = should_rotate(ch);
        draw_glyph(
            &mut self.image,
            self.font,
            ch,
            self.column_x,
            self.y,
            self.options.font_size,
            rotate,
        );
        self.advance_cell();
    }

    fn advance_cell(&mut self) {
        self.y += self.options.font_size.ceil() as i32;
        if self.y + self.options.font_size as i32 >= self.bottom() {
            self.new_column();
        }
    }

    fn new_column(&mut self) {
        self.y = self.options.margins.vertical as i32;
        self.column_x -= (self.options.font_size + self.options.line_gap).ceil() as i32;
        if self.column_x < self.options.margins.horizontal as i32 {
            if let Err(err) = self.finish_page() {
                eprintln!("failed to save page: {err:#}");
                self.stopped = true;
            }
        }
    }

    fn finish_page(&mut self) -> Result<()> {
        if self.stopped {
            return Ok(());
        }
        if self
            .options
            .max_pages
            .is_some_and(|limit| self.rendered >= limit)
        {
            self.stopped = true;
            return Ok(());
        }
        let path = self.output.join(format!("page_{:04}.png", self.page_index));
        self.image
            .save(&path)
            .with_context(|| format!("failed to save {}", path.display()))?;
        self.rendered += 1;
        self.page_index += 1;
        self.image = blank_page(self.options.page_size);
        self.column_x = self.options.page_size.0 as i32
            - self.options.margins.horizontal as i32
            - self.options.font_size as i32;
        self.y = self.options.margins.vertical as i32;
        Ok(())
    }

    fn flush(mut self) -> Result<usize> {
        if !self.stopped {
            self.finish_page()?;
        }
        Ok(self.rendered)
    }

    fn bottom(&self) -> i32 {
        self.options.page_size.1 as i32 - self.options.margins.vertical as i32
    }
}

fn blank_page(size: (u32, u32)) -> GrayImage {
    GrayImage::from_pixel(size.0, size.1, Luma([255]))
}

fn should_rotate(ch: char) -> bool {
    ch.is_ascii_alphanumeric() || matches!(ch, '!' | '?' | ':' | ';' | ',' | '.')
}

fn draw_glyph(
    image: &mut GrayImage,
    font: &FontArc,
    ch: char,
    cell_x: i32,
    cell_y: i32,
    font_size: f32,
    rotate: bool,
) {
    if is_vertical_bar(ch) {
        draw_vertical_bar(image, cell_x, cell_y, font_size);
    } else if rotate {
        draw_rotated_glyph(image, font, ch, cell_x, cell_y, font_size);
    } else {
        draw_upright_glyph(image, font, ch, cell_x, cell_y, font_size);
    }
}

fn is_vertical_bar(ch: char) -> bool {
    matches!(ch, 'ー' | '―' | '－' | '—' | '─')
}

fn draw_vertical_bar(image: &mut GrayImage, cell_x: i32, cell_y: i32, font_size: f32) {
    let x = cell_x + (font_size * 0.50).round() as i32;
    let y0 = cell_y + (font_size * 0.16).round() as i32;
    let y1 = cell_y + (font_size * 0.84).round() as i32;
    let width = (font_size / 14.0).round().max(1.0) as i32;
    for y in y0..=y1 {
        for dx in 0..width {
            blend_pixel(image, x + dx, y, 0);
        }
    }
}

fn draw_upright_glyph(
    image: &mut GrayImage,
    font: &FontArc,
    ch: char,
    cell_x: i32,
    cell_y: i32,
    font_size: f32,
) {
    let ch = vertical_substitute(ch);
    let scale = PxScale::from(font_size);
    let scaled = font.as_scaled(scale);
    let glyph_id = scaled.glyph_id(ch);
    let probe = glyph_id.with_scale_and_position(scale, point(0.0, 0.0));
    let Some(outlined) = font.outline_glyph(probe) else {
        return;
    };
    let bounds = outlined.px_bounds();
    let (offset_x, offset_y) = vertical_offset(ch, font_size);
    let draw_x =
        cell_x + ((font_size - bounds.width()) / 2.0 - bounds.min.x + offset_x).round() as i32;
    let draw_y =
        cell_y + ((font_size - bounds.height()) / 2.0 - bounds.min.y + offset_y).round() as i32;
    let glyph = glyph_id.with_scale_and_position(scale, point(draw_x as f32, draw_y as f32));
    if let Some(outlined) = font.outline_glyph(glyph) {
        outlined.draw(|gx, gy, coverage| {
            let value = (255.0 * (1.0 - coverage)).round() as u8;
            blend_pixel(image, draw_x + gx as i32, draw_y + gy as i32, value);
        });
    }
}

fn vertical_substitute(ch: char) -> char {
    match ch {
        '、' => '︑',
        '。' => '︒',
        '，' | '､' => '︐',
        '．' | '｡' => '︒',
        '「' => '﹁',
        '」' => '﹂',
        '『' => '﹃',
        '』' => '﹄',
        '（' | '(' => '︵',
        '）' | ')' => '︶',
        '［' | '[' => '︷',
        '］' | ']' => '︸',
        '｛' | '{' => '︹',
        '｝' | '}' => '︺',
        '…' => '︙',
        '：' => '︓',
        '；' => '︔',
        _ => ch,
    }
}

fn vertical_offset(ch: char, font_size: f32) -> (f32, f32) {
    if is_small_kana(ch) {
        // Horizontal Japanese fonts place small kana for yoko-gumi. For basic tate-gumi,
        // nudge them toward the upper/right area of the em box until real vert glyphs exist.
        (font_size * 0.16, -font_size * 0.14)
    } else {
        (0.0, 0.0)
    }
}

fn is_small_kana(ch: char) -> bool {
    matches!(
        ch,
        'ぁ' | 'ぃ'
            | 'ぅ'
            | 'ぇ'
            | 'ぉ'
            | 'っ'
            | 'ゃ'
            | 'ゅ'
            | 'ょ'
            | 'ゎ'
            | 'ァ'
            | 'ィ'
            | 'ゥ'
            | 'ェ'
            | 'ォ'
            | 'ッ'
            | 'ャ'
            | 'ュ'
            | 'ョ'
            | 'ヮ'
            | 'ヵ'
            | 'ヶ'
    )
}

fn draw_rotated_glyph(
    image: &mut GrayImage,
    font: &FontArc,
    ch: char,
    cell_x: i32,
    cell_y: i32,
    font_size: f32,
) {
    let mut temp = GrayImage::from_pixel(
        font_size.ceil() as u32 + 8,
        font_size.ceil() as u32 + 8,
        Luma([255]),
    );
    draw_upright_glyph(&mut temp, font, ch, 4, 4, font_size);
    let size = font_size.ceil() as i32;
    for y in 0..size {
        for x in 0..size {
            let src_x = x + 4;
            let src_y = y + 4;
            if src_x < 0 || src_y < 0 {
                continue;
            }
            let value = temp.get_pixel(src_x as u32, src_y as u32)[0];
            if value < 255 {
                let dst_x = cell_x + size - y;
                let dst_y = cell_y + x;
                blend_pixel(image, dst_x, dst_y, value);
            }
        }
    }
}

fn blend_pixel(image: &mut GrayImage, x: i32, y: i32, value: u8) {
    if x < 0 || y < 0 || x >= image.width() as i32 || y >= image.height() as i32 {
        return;
    }
    let pixel = image.get_pixel_mut(x as u32, y as u32);
    pixel[0] = pixel[0].min(value);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn resolves_epub_relative_paths() {
        assert_eq!(
            resolve_zip_path("OPS", "chapter.xhtml"),
            "OPS/chapter.xhtml"
        );
        assert_eq!(
            resolve_zip_path("OPS/Text", "../Images/a.png"),
            "OPS/Images/a.png"
        );
    }

    #[test]
    fn extracts_basic_xhtml_text_without_ruby_rt() {
        let xhtml = r#"
            <html xmlns="http://www.w3.org/1999/xhtml">
              <head><title>題名</title></head>
              <body>
                <p>吾輩は<ruby>猫<rt>ねこ</rt></ruby>である。</p>
                <p>ABC<span>DEF</span></p>
              </body>
            </html>
        "#;
        let (title, text) = extract_xhtml_text(xhtml).unwrap();
        assert_eq!(title.as_deref(), Some("題名"));
        assert!(text.contains("吾輩は猫である。"));
        assert!(text.contains("ABC DEF"));
        assert!(!text.contains("ねこ"));
    }
}
