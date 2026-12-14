#!/usr/bin/env python3
"""生成 积分管家（points-hub）应用图标：3D 玻璃立体风格。

设计规范见 techfunway-agent 仓库 .agents/skills/icon-design；
设计源是 design/icon/icon.svg（1024 viewBox，玻璃底板 + 金币堆叠 + 星形徽记）。

输出：
  design/icon/icon-{16,32,64,180,256,512,1024}.png    设计母版
  web/public/favicon.svg、favicon-{16,32,192,512}.png、apple-touch-icon.png、favicon.ico
  fnpack/ICON.PNG（64）、ICON_256.PNG（256）、app/ui/images/icon_{64,256}.png

用法：在仓库根目录运行 python3 scripts/generate_icon.py
依赖：优先 rsvg-convert（brew install librsvg）；
      没有时回退到本机 Chrome / Edge 无头渲染（保留圆角外的透明通道，不产生白底）。
"""

import os
import shutil
import struct
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "design/icon/icon.svg"

MASTER_SIZES = [16, 32, 64, 180, 256, 512, 1024]
WEB_SIZES = {"favicon-16.png": 16, "favicon-32.png": 32, "favicon-192.png": 192, "favicon-512.png": 512}
ICO_SIZES = [16, 32, 48, 64, 128, 256]


def render_rsvg(size: int, out: Path):
    out.parent.mkdir(parents=True, exist_ok=True)
    subprocess.run(
        ["rsvg-convert", "--format", "png", "--width", str(size), "--height", str(size),
         "--output", str(out), str(SRC)],
        check=True,
    )


def downscale(src: Path, size: int, out: Path):
    """从 1024 母版缩到目标尺寸（浏览器兜底路径专用）。"""
    out.parent.mkdir(parents=True, exist_ok=True)
    sips = shutil.which("sips")
    if sips:
        subprocess.run(
            [sips, "-z", str(size), str(size), str(src), "--out", str(out)],
            check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        return
    try:
        from PIL import Image
    except ImportError:
        sys.exit("缺少缩放工具：装 librsvg（brew install librsvg），或用 macOS 自带 sips，或装 Pillow")
    Image.open(src).resize((size, size), Image.LANCZOS).save(out)


def find_browser():
    """按顺序找可用的 Chromium 内核浏览器，用于无头截图渲染。"""
    candidates = [
        os.environ.get("CHROME_BIN", ""),
        "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
        "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
        "/usr/bin/google-chrome",
        "/usr/bin/chromium",
        "/usr/bin/chromium-browser",
    ]
    for c in candidates:
        if c and Path(c).exists():
            return c
    return None


def render_browser(size: int, out: Path, browser: str):
    """用 Chrome/Edge 无头模式截图：SVG 铺满视口，圆角外保持透明。"""
    out.parent.mkdir(parents=True, exist_ok=True)
    svg = SRC.read_text(encoding="utf-8")
    html = (
        '<!doctype html><html><head><meta charset="utf-8"><style>'
        "html,body{margin:0;padding:0;background:transparent;width:100%;height:100%;overflow:hidden}"
        "svg{display:block;width:100vw;height:100vh}"
        "</style></head><body>" + svg + "</body></html>"
    )
    with tempfile.TemporaryDirectory() as td:
        page = Path(td) / "icon.html"
        page.write_text(html, encoding="utf-8")
        subprocess.run(
            [browser, "--headless=new", "--disable-gpu", "--hide-scrollbars",
             "--no-first-run", "--force-device-scale-factor=1",
             "--default-background-color=00000000",
             f"--user-data-dir={Path(td) / 'profile'}",
             f"--window-size={size},{size}", f"--screenshot={out}",
             page.as_uri()],
            check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )


def main():
    if not SRC.exists():
        sys.exit(f"缺少设计源 {SRC}，先定稿 icon.svg 再运行本脚本")
    has_rsvg = shutil.which("rsvg-convert") is not None
    browser = find_browser()
    if not has_rsvg and not browser:
        sys.exit("缺少渲染工具：安装 librsvg（brew install librsvg），或装 Chrome/Edge 供无头渲染")
    if has_rsvg:
        render = render_rsvg
    else:
        # 浏览器兜底：macOS 上 Chrome/Edge 会把小于 ~500px 的窗口强制放大，
        # `--window-size=256,256 --screenshot` 截出来只剩左上角一块（2026-12-14 实测，积分管家
        # 的 256 图标只剩半张）。所以只让浏览器渲染一次 1024 母版，其余尺寸从母版缩。
        master = ROOT / "tmp/icon-master-1024.png"

        def render_browser_scaled(size: int, out: Path):
            if size == 1024:
                render_browser(1024, out, browser)
                master.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(out, master)
                return
            if not master.exists():
                master.parent.mkdir(parents=True, exist_ok=True)
                render_browser(1024, master, browser)
            downscale(master, size, out)

        render = render_browser_scaled

    # 1. 设计母版
    for s in MASTER_SIZES:
        render(s, ROOT / f"design/icon/icon-{s}.png")

    # 2. web 站点图标
    web = ROOT / "web/public"
    web.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(SRC, web / "favicon.svg")
    for name, s in WEB_SIZES.items():
        render(s, web / name)
    render(180, web / "apple-touch-icon.png")

    # favicon.ico：PNG-in-ICO，Windows/浏览器均支持，避免依赖 Pillow
    pngs = []
    for s in ICO_SIZES:
        p = ROOT / f"tmp/ico-{s}.png"
        render(s, p)
        pngs.append((s, p.read_bytes()))
    header = struct.pack("<HHH", 0, 1, len(pngs))
    offset = 6 + 16 * len(pngs)
    entries, payload = b"", b""
    for s, data in pngs:
        dim = 0 if s >= 256 else s
        entries += struct.pack("<BBBBHHII", dim, dim, 0, 0, 1, 32, len(data), offset)
        offset += len(data)
        payload += data
    (web / "favicon.ico").write_bytes(header + entries + payload)

    # 3. fnOS 打包图标
    (ROOT / "fnpack/app/ui/images").mkdir(parents=True, exist_ok=True)
    render(64, ROOT / "fnpack/ICON.PNG")
    render(256, ROOT / "fnpack/ICON_256.PNG")
    render(64, ROOT / "fnpack/app/ui/images/icon_64.png")
    render(256, ROOT / "fnpack/app/ui/images/icon_256.png")

    print("icons regenerated (3D glass):", "rsvg-convert" if has_rsvg else "headless browser")


if __name__ == "__main__":
    main()
