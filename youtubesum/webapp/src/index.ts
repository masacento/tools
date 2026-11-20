import { Hono } from "hono";
import { marked } from "marked";

type Bindings = {
    BUCKET: R2Bucket;
};

const app = new Hono<{ Bindings: Bindings }>();

const css = `
  * { box-sizing: border-box; }
  body {
    font-family: 'Inter', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;
    max-width: 720px;
    margin: 0 auto;
    padding: 40px 20px;
    line-height: 1.7;
    color: #1a1a1a;
    background: #fff;
  }

  a { color: #000; }
  a:hover { color: #666; }
  .date-group {
    margin-bottom: 40px;
  }
  .date-header {
    font-size: 13px;
    font-weight: 500;
    color: #888;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    margin-bottom: 16px;
    padding-bottom: 8px;
    border-bottom: 1px solid #eee;
  }
  .summary-list {
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .summary-list li {
    padding: 16px 0;
    border-bottom: 1px solid #f0f0f0;
  }
  .summary-list li:last-child {
    border-bottom: none;
  }
  .summary-list a {
    text-decoration: none;
    display: block;
  }
  .summary-list .title {
    font-size: 16px;
    font-weight: 500;
    line-height: 1.4;
    margin-bottom: 6px;
  }
  .summary-list .background {
    font-size: 14px;
    color: #666;
    line-height: 1.5;
    display: -webkit-box;
    -webkit-line-clamp: 4;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .back {
    margin-bottom: 32px;
    font-size: 14px;
  }
  .back a {
    color: #666;
    text-decoration: none;
  }
  .back a:hover { color: #000; }
  .actions {
    display: flex;
    gap: 12px;
    margin-bottom: 32px;
  }
  .action-btn {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
    padding: 8px 14px;
    background: #f5f5f5;
    color: #333;
    text-decoration: none;
    border-radius: 6px;
    transition: background 0.2s;
  }
  .action-btn:hover {
    background: #eee;
    color: #000;
  }
  .action-btn svg {
    width: 16px;
    height: 16px;
  }
  .content h1 {
    font-size: 28px;
    font-weight: 600;
    line-height: 1.3;
    margin: 0 0 16px 0;
  }
  .content h2 {
    font-size: 18px;
    font-weight: 600;
    margin: 40px 0 16px 0;
    color: #000;
  }
  .content p {
    margin: 0 0 16px 0;
    color: #333;
  }
  .content a {
    color: #0066cc;
  }
  @media (max-width: 600px) {
    body { padding: 24px 16px; }
    .content h1 { font-size: 24px; }
  }
`;

const playIcon = `<svg viewBox="0 0 24 24" fill="currentColor"><path d="M8 5v14l11-7z"/></svg>`;
const docIcon = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/></svg>`;

function layout(title: string, content: string): string {
    return `<!DOCTYPE html>
<html lang="ja">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>${title}</title>
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
  <link href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600&display=swap" rel="stylesheet">
  <style>${css}</style>
</head>
<body>
  <main>
    ${content}
  </main>
</body>
</html>`;
}

interface SummaryFile {
    key: string;
    title: string;
    background: string;
    videoId: string;
    date: string;
}

function parseDate(key: string): string {
    const match = key.match(/youtube\/(\d+)\/(\d+)\/(\d+)\//);
    if (match) {
        return `${match[1]}/${match[2].padStart(2, "0")}/${match[3].padStart(2, "0")}`;
    }
    return "";
}

function formatDateHeader(dateStr: string): string {
    const [year, month, day] = dateStr.split("/");
    const months = [
        "January",
        "February",
        "March",
        "April",
        "May",
        "June",
        "July",
        "August",
        "September",
        "October",
        "November",
        "December",
    ];
    return `${months[parseInt(month) - 1]} ${parseInt(day)}, ${year}`;
}

function extractVideoId(key: string): string {
    const match = key.match(/\/([^/]+)\.md$/);
    return match ? match[1] : "";
}

function parseMdMeta(md: string): { title: string; background: string } {
    const titleMatch = md.match(/^#\s+(.+)$/m);
    const bgMatch = md.match(/^Background:\s*(.+)$/m);
    return {
        title: titleMatch ? titleMatch[1] : "",
        background: bgMatch ? bgMatch[1] : "",
    };
}

function getDatePrefixes(offset: number = 0): string[] {
    const prefixes: string[] = [];
    const now = new Date();
    const jstOffset = 9 * 60 * 60 * 1000; // UTC+9
    const jstNow = new Date(now.getTime() + jstOffset);
    const start = offset * 7;
    for (let i = start; i < start + 7; i++) {
        const d = new Date(jstNow);
        d.setDate(d.getDate() - i);
        prefixes.push(
            `youtube/${d.getFullYear()}/${d.getMonth() + 1}/${d.getDate()}/`,
        );
    }
    return prefixes;
}

const PREFIX = "7Z9ZaPc87k8v";

// List page with pagination
app.get(`/${PREFIX}`, async (c) => {
    return listPage(c, 0);
});

app.get(`/${PREFIX}/page/:page`, async (c) => {
    const page = parseInt(c.req.param("page")) || 0;
    return listPage(c, page);
});

async function listPage(c: any, page: number) {
    const prefixes = getDatePrefixes(page);
    const allFiles: SummaryFile[] = [];

    for (const prefix of prefixes) {
        const list = await c.env.BUCKET.list({ prefix });
        const mdObjects = list.objects.filter((obj) => obj.key.endsWith(".md"));

        for (const obj of mdObjects) {
            const file = await c.env.BUCKET.get(obj.key);
            if (!file) continue;
            const md = await file.text();
            const meta = parseMdMeta(md);

            allFiles.push({
                key: obj.key,
                title: meta.title,
                background: meta.background,
                videoId: extractVideoId(obj.key),
                date: parseDate(obj.key),
            });
        }
    }

    // Group by date
    const grouped = new Map<string, SummaryFile[]>();
    for (const f of allFiles) {
        if (!grouped.has(f.date)) {
            grouped.set(f.date, []);
        }
        grouped.get(f.date)!.push(f);
    }

    // Sort dates descending
    const sortedDates = [...grouped.keys()].sort((a, b) => b.localeCompare(a));

    let html = "";
    for (const date of sortedDates) {
        const files = grouped.get(date)!;
        const itemsHtml = files
            .map((f) => {
                const path = f.key.replace("youtube/", "");
                return `<li>
        <a href="/${PREFIX}/view/${path}">
          <div class="title">${f.title}</div>
          <div class="background">${f.background}</div>
        </a>
      </li>`;
            })
            .join("\n");

        html += `
      <div class="date-group">
        <div class="date-header">${formatDateHeader(date)}</div>
        <ul class="summary-list">${itemsHtml}</ul>
      </div>
    `;
    }

    if (!html) {
        html = "<p>No notes in this period.</p>";
    }

    // More link
    const nextPage = page + 1;
    html += `
      <div style="margin-top: 40px; padding-top: 20px; border-top: 1px solid #eee;">
        <a href="/${PREFIX}/page/${nextPage}" style="font-size: 14px;">More →</a>
      </div>
    `;

    return c.html(layout("vnote", html));
}

// Transcript page
app.get(`/${PREFIX}/transcript/*`, async (c) => {
    const path = c.req.path
        .replace(`/${PREFIX}/transcript/`, "")
        .replace(".md", ".txt");
    const key = `youtube/${path}`;

    const obj = await c.env.BUCKET.get(key);
    if (!obj) {
        return c.html(
            layout(
                "Not Found",
                `<p>Transcript not found. <a href="/${PREFIX}">Back to list</a></p>`,
            ),
            404,
        );
    }

    const text = await obj.text();
    const videoId = path.match(/([^/]+)\.txt$/)?.[1] || "";
    const ytUrl = `https://www.youtube.com/watch?v=${videoId}`;

    const content = `
    <div class="back"><a href="/${PREFIX}">← Back</a></div>
    <div class="content">
      <h1>Transcript</h1>
      <div class="actions">
        <a class="action-btn" href="${ytUrl}" target="_blank">${playIcon} Watch on YouTube</a>
      </div>
      <pre style="white-space: pre-wrap; font-size: 14px; line-height: 1.8; color: #444;">${text}</pre>
    </div>
  `;

    return c.html(layout("Transcript", content));
});

// Detail page
app.get(`/${PREFIX}/view/*`, async (c) => {
    const path = c.req.path.replace(`/${PREFIX}/view/`, "");
    const key = `youtube/${path}`;

    const obj = await c.env.BUCKET.get(key);
    if (!obj) {
        return c.html(
            layout(
                "Not Found",
                `<p>Not found. <a href="/${PREFIX}">Back to list</a></p>`,
            ),
            404,
        );
    }

    const md = await obj.text();

    // Extract title from first h1
    const titleMatch = md.match(/^#\s+(.+)$/m);
    const title = titleMatch ? titleMatch[1] : "";

    // Extract YouTube URL
    const urlMatch = md.match(
        /URL:\s*(https:\/\/www\.youtube\.com\/watch\?v=([^\s]+))/,
    );
    const ytUrl = urlMatch ? urlMatch[1] : "";

    // Remove title and URL lines from markdown before converting
    const cleanMd = md
        .replace(/^#\s+.+$/m, "")
        .replace(/^URL:\s*.+$/m, "")
        .trim();

    const html = await marked(cleanMd);

    const actions = `
    <div class="actions">
      ${ytUrl ? `<a class="action-btn" href="${ytUrl}" target="_blank">${playIcon} Watch on YouTube</a>` : ""}
      <a class="action-btn" href="/${PREFIX}/transcript/${path}">${docIcon} View Transcript</a>
    </div>
  `;

    const content = `
    <div class="back"><a href="/${PREFIX}">← Back</a></div>
    <div class="content">
      <h1>${title}</h1>
      ${actions}
      ${html}
    </div>
  `;

    return c.html(layout(title, content));
});

export default app;
