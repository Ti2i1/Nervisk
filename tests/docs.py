"""Check repository links in project documentation without making network requests."""
from pathlib import Path
import re
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parents[1]
documents = [*ROOT.glob("*.md"), *(ROOT / "docs").rglob("*.md")]
failures = []
links = 0
for doc in documents:
    text = doc.read_text(encoding="utf-8")
    for href in re.findall(r'(?:\]\(|(?:href|src|srcset)=")([^\s)"<>]+)', text):
        url = urlsplit(href)
        if url.scheme or url.netloc:
            continue
        target = (doc.parent / unquote(url.path)).resolve() if url.path else doc
        links += 1
        if not target.is_relative_to(ROOT) or not target.is_file():
            failures.append(f"{doc.name} -> {href}")
        elif url.fragment and target.suffix == ".md":
            titles = re.findall(r"^#+ (.+)$", target.read_text(encoding="utf-8"), re.M)
            anchors = {re.sub(r"[^\w -]", "", t.lower()).replace(" ", "-") for t in titles}
            if unquote(url.fragment) not in anchors:
                failures.append(f"{doc.name} -> {href}")
if failures:
    raise SystemExit("\n".join(failures))
print(f"Verified {links} local references across {len(documents)} Markdown files")
