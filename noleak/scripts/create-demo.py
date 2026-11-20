#!/usr/bin/env python3
"""Create 10 locally generated credentials matching real provider formats."""
from pathlib import Path
import random
import string
from datetime import date, timedelta
import json

rng = random.Random(20261018)
def chars(n, alphabet=string.ascii_letters + string.digits):
    return ''.join(rng.choice(alphabet) for _ in range(n))

docs = [
 ('01-github.md', 'GitHub リリースの自動化', 'リリース用リポジトリへのタグとリリースノートの登録に使う。', 'GITHUB_TOKEN', 'ghp_' + chars(36)),
 ('02-slack.md', 'Slack 障害通知', '監視サーバーから運用チャンネルへ障害を通知するBotの認証情報。', 'SLACK_BOT_TOKEN', 'xoxb-' + chars(12, string.digits) + '-' + chars(12, string.digits) + '-' + chars(24)),
 ('03-stripe.md', 'Stripe 決済バックエンド', 'サーバー側で請求とサブスクリプションを管理するための認証情報。', 'STRIPE_SECRET_KEY', 'sk_live_' + chars(24)),
 ('04-sendgrid.md', 'SendGrid トランザクションメール', '登録確認メールとパスワード再設定メールの送信に使う。', 'SENDGRID_API_KEY', 'SG.' + chars(22) + '.' + chars(43)),
 ('05-npm.md', 'npm パッケージ公開', 'CIから社内SDKを公開する際に使う。', 'NPM_TOKEN', 'npm_' + chars(36)),
 ('06-pypi.md', '旧Pythonパッケージの公開', 'パッケージの提供は終了し、新しいリポジトリへ移行済み。', 'PYPI_TOKEN', 'pypi-AgEIcHlwaS5vcmc' + chars(100)),
 ('07-gitlab.md', 'GitLab 旧CI連携', '以前のビルドサーバー用。該当ジョブは廃止済み。', 'GITLAB_TOKEN', 'glpat-' + chars(20)),
 ('08-huggingface.md', 'Hugging Face モデル取得', '社内推論サーバーがモデルファイルを取得するために使う。', 'HF_TOKEN', 'hf_' + chars(34, string.ascii_letters)),
 ('09-digitalocean.md', 'DigitalOcean 開発環境', '開発用インスタンスとネットワーク設定の管理に使う。', 'DIGITALOCEAN_TOKEN', 'dop_v1_' + chars(64, '0123456789abcdef')),
 ('10-shopify.md', 'Shopify 商品同期', '商品情報と在庫を基幹システムへ同期するための認証情報。', 'SHOPIFY_ACCESS_TOKEN', 'shpat_' + chars(32, '0123456789abcdef')),
]
root = Path(__file__).resolve().parent.parent / 'examples' / 'obsidian-vault'
root.mkdir(parents=True, exist_ok=True)
(root / '.obsidian').mkdir(exist_ok=True)
(root / '.obsidian' / 'app.json').write_text('{}\n')
for i, (filename, title, purpose, variable, token) in enumerate(docs):
    created = (date(2026, 9, 4) + timedelta(days=i*3)).isoformat()
    filename = f'{created} {title}.md'
    path = root / filename
    if path.exists():
        raise SystemExit(f'Existing file left untouched: {path}')
    path.write_text(f'---\ntitle: {json.dumps(title, ensure_ascii=False)}\ndate: {created}\ncreated: {created}T09:30:00+09:00\ntags:\n  - infrastructure\n  - credentials\n---\n\n# {title}\n\n{purpose}\n\n関連: [[サービス運用]]\n\n```env\n{variable}={token}\n```\n', encoding='utf-8')
print(f'Created {len(docs)} synthetic credential files: {root}')
