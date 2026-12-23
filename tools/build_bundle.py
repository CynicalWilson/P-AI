"""Assemble the 'pai' bundle that apps ship: pai-host + package.json + runtime + models.

    python tools/build_bundle.py --out dist/pai --backends vulkan,cpu,cuda \
        --model main=path/to/gemma-4-E2B_q4_0-it.gguf --model draft=path/to/gemma-4-E2B-it-qat-assistant-q4_0-exact.gguf

Runtimes are downloaded from the pinned llama.cpp release into .cache/ if not there yet. Models not given with
--model are downloaded from Hugging Face into .cache/models/ (3.41 GB, once). pai-host is built with Go if
dist/pai-host.exe is missing. So with Go and Python installed, `python tools/build_bundle.py` alone is enough.
--slim leaves the models out (the SDK's connect(fetch=True) downloads them on first run).
--download-backends cuda leaves NVIDIA's CUDA runtime out and lists it in package.json instead: 'pai-host fetch'
then downloads it from the llama.cpp release on PCs with an NVIDIA GPU. --public is --slim plus that; it is what
the project's GitHub releases are built with, so they never redistribute NVIDIA files.
Release archives and model files are pinned by size and sha256 below, so a slim bundle needs no model download.
Standard library only.
"""
import argparse, hashlib, io, json, os, shutil, sys, urllib.request, zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
LLAMA_BUILD = "b13638"
RUNTIME_ID = f"llama-{LLAMA_BUILD}"
REL = f"https://github.com/ggml-org/llama.cpp/releases/download/{LLAMA_BUILD}/"
ZIPS = {  # backend -> release assets as (name, size, sha256); cuda also needs NVIDIA's runtime libraries
    "cpu": [(f"llama-{LLAMA_BUILD}-bin-win-cpu-x64.zip", 27764963,
             "a95433848762a7c73f20f34df741c4b537e4b4b64b7807c09fd927f0ff731079")],
    "vulkan": [(f"llama-{LLAMA_BUILD}-bin-win-vulkan-x64.zip", 31158109,
                "3fcf65cb3fcf67e4d8f5aef195891af0b5f789bd2da34deddda16f36cd773b05")],
    "cuda": [(f"llama-{LLAMA_BUILD}-bin-win-cuda-13.5-x64.zip", 241000617,
              "fd48ef33c75a1e04cd74f54668caff12edf4119885ee41a0ee20237bea649c64"),
             ("cudart-llama-bin-win-cuda-13.5-x64.zip", 426314199,
              "c2bf4cc202bfbaaa7a0b75f5082457c3811326947bb216059b72839d844e9cba")],
}
MODELS = {  # role -> (id, default file name, download url, size, sha256)
    "main": ("gemma-4-e2b-it-qat-q4_0", "gemma-4-E2B_q4_0-it.gguf",
             "https://huggingface.co/google/gemma-4-E2B-it-qat-q4_0-gguf/resolve/main/gemma-4-E2B_q4_0-it.gguf",
             3349516256, "fa401b55b07ee70a54c6dae3903c783a6e65064312529ea57175cb5f8dec6634"),
    "draft": ("gemma-4-e2b-it-qat-mtp-q4_0", "gemma-4-E2B-it-qat-assistant-q4_0-exact.gguf",
              "https://huggingface.co/xbill9/gemma-4-E2B-it-qat-assistant-q4_0-exact-gguf/resolve/main/gemma-4-E2B-it-qat-assistant-q4_0-exact.gguf",
              59236000, "060f5a0158f8120d25137866b90e04e21cd0d2d23de1db7a9cc3b7f00e60bd11"),
}
# llama.cpp release zips carry every tool; the host only needs llama-server and its libraries.
SKIP = {"llama-cli-impl.dll", "llama-bench-impl.dll", "llama-batched-bench-impl.dll", "llama-completion-impl.dll",
        "llama-perplexity-impl.dll", "llama-quantize-impl.dll", "llama-fit-params-impl.dll", "ggml-rpc-server.exe"}
SERVER_DEFAULTS = {"ctx": 32768, "parallel": 4, "sleep_idle_seconds": 300, "min_free_vram_mib": 2500,
                   "min_free_vram_mib_vulkan": 3500, "draft_n_max": 2, "alias": "gemma-4-e2b"}


def runtime_dir(backend):
    d = ROOT / ".cache" / "runtime" / RUNTIME_ID / backend
    if (d / "llama-server.exe").exists():
        return d
    d.mkdir(parents=True, exist_ok=True)
    for name, size, digest in ZIPS[backend]:
        print(f"downloading {name}", flush=True)
        with urllib.request.urlopen(REL + name, timeout=1200) as r:
            data = r.read()
        if len(data) != size or hashlib.sha256(data).hexdigest() != digest:
            shutil.rmtree(d)
            sys.exit(f"{name}: size or sha256 does not match the pinned value")
        zipfile.ZipFile(io.BytesIO(data)).extractall(d)
    return d


def model_file(role):
    """Download a model into .cache/models once and return its path."""
    _, fname, url, _, _ = MODELS[role]
    d = ROOT / ".cache" / "models"
    d.mkdir(parents=True, exist_ok=True)
    p = d / fname
    if p.exists():
        return p
    print(f"downloading {fname} from {url}", flush=True)
    part = p.with_suffix(".part")
    with urllib.request.urlopen(url, timeout=1200) as r, open(part, "wb") as f:
        shutil.copyfileobj(r, f, 1 << 22)
    part.replace(p)
    return p


def build_host(dst):
    """Cross-compile pai-host for Windows x64 (needs Go 1.22+)."""
    go = shutil.which("go")
    if not go:
        sys.exit(f"pai-host not found at {dst} and Go is not installed; install Go 1.22+ or pass --pai-host")
    print("building pai-host", flush=True)
    env = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0")
    import subprocess
    subprocess.run([go, "build", "-trimpath", "-ldflags", "-s -w", "-o", str(dst), "."], cwd=ROOT / "host",
                   env=env, check=True)


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 22), b""):
            h.update(chunk)
    return h.hexdigest()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default=str(ROOT / "dist" / "pai"))
    ap.add_argument("--version", default="0.3.0", help="package version (newer bundles update the shared store)")
    ap.add_argument("--backends", default="vulkan,cpu,cuda", help="comma list of cuda, vulkan, cpu")
    ap.add_argument("--model", action="append", default=[], help="role=path, role is main or draft")
    ap.add_argument("--pai-host", default=str(ROOT / "dist" / "pai-host.exe"))
    ap.add_argument("--slim", action="store_true", help="leave model files out; they are downloaded on first run")
    ap.add_argument("--download-backends", default="",
                    help="comma list of backends left out of the bundle and downloaded by 'pai-host fetch' (cuda)")
    ap.add_argument("--public", action="store_true",
                    help="bundle for public release: --slim --download-backends cuda (no NVIDIA files inside)")
    a = ap.parse_args()
    if a.public:
        a.slim = True
        a.download_backends = a.download_backends or "cuda"
    downloads = [b.strip() for b in a.download_backends.split(",") if b.strip()]

    out = Path(a.out)
    if out.exists():
        shutil.rmtree(out)
    (out / "models").mkdir(parents=True)
    backends = [b.strip() for b in a.backends.split(",") if b.strip()]
    for b in downloads:
        if b not in backends:
            backends.append(b)

    for b in backends:
        if b in downloads:
            print(f"runtime {b}: not bundled, 'pai-host fetch' downloads it", flush=True)
            continue
        src = runtime_dir(b)
        dst = out / "runtime" / RUNTIME_ID / b
        dst.mkdir(parents=True)
        for f in src.iterdir():
            if f.is_file() and f.name not in SKIP and (f.suffix == ".dll" or f.name == "llama-server.exe"
                                                       or f.name.upper().startswith("LICENSE")):
                shutil.copy2(f, dst / f.name)
        print(f"runtime {b}: {sum(f.stat().st_size for f in dst.iterdir()) / 1e6:.0f} MB", flush=True)

    paths = dict(m.split("=", 1) for m in a.model)
    models = []
    for role, (mid, fname, url, size, digest) in MODELS.items():
        if a.slim and role not in paths:
            # pinned: no need to download 3.41 GB just to hash it
            models.append({"id": mid, "role": role, "file": fname, "size": size, "sha256": digest, "url": url})
            continue
        p = Path(paths[role]) if role in paths else model_file(role)
        print(f"hashing {p.name}", flush=True)
        h = sha256(p)
        if h != digest:
            print(f"warning: {p.name} differs from the pinned {fname}; the bundle uses this file's hash", flush=True)
        models.append({"id": mid, "role": role, "file": fname, "size": p.stat().st_size, "sha256": h, "url": url})
        if not a.slim:
            shutil.copyfile(p, out / "models" / fname)

    host = Path(a.pai_host)
    if not host.exists():
        build_host(host)
    shutil.copy2(host, out / "pai-host.exe")

    runtime = {"id": RUNTIME_ID, "backends": backends}
    if downloads:
        runtime["downloads"] = {b: [{"url": REL + n, "size": sz, "sha256": h} for n, sz, h in ZIPS[b]]
                                for b in downloads}
    pkg = {"package_version": a.version, "api": 1, "runtime": runtime, "models": models, "server": SERVER_DEFAULTS}
    (out / "package.json").write_text(json.dumps(pkg, indent=2), encoding="utf-8")
    for f in ("NOTICE.md",):
        if (ROOT / f).exists():
            shutil.copy2(ROOT / f, out / f)
    if (ROOT / "LICENSES").is_dir():
        shutil.copytree(ROOT / "LICENSES", out / "LICENSES")
    total = sum(f.stat().st_size for f in out.rglob("*") if f.is_file())
    print(f"bundle ready: {out} ({total / 1e9:.2f} GB)")


if __name__ == "__main__":
    main()
