"""Finding, installing and starting the shared host (pai-host)."""
import json
import os
import subprocess
import sys
import urllib.request
from pathlib import Path

from .errors import HostUnavailable

EXE = "pai-host.exe" if os.name == "nt" else "pai-host"


def home() -> Path:
    """The shared store: PAI_HOME, else %LOCALAPPDATA%\\P-AI (Windows)."""
    if os.environ.get("PAI_HOME"):
        return Path(os.environ["PAI_HOME"])
    if os.name == "nt" and os.environ.get("LOCALAPPDATA"):
        return Path(os.environ["LOCALAPPDATA"]) / "P-AI"
    base = os.environ.get("XDG_CACHE_HOME") or str(Path.home() / ".cache")
    return Path(base) / "P-AI"


def read_host_file():
    try:
        return json.loads((home() / "host.json").read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None


def is_healthy(info, timeout=2.0) -> bool:
    req = urllib.request.Request(info["base_url"] + "/health", headers={"Authorization": "Bearer " + info["token"]})
    try:
        with _opener.open(req, timeout=timeout) as r:
            return r.status == 200
    except Exception:
        return False


# Never use the system proxy for 127.0.0.1.
_opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def default_bundle_dir():
    """PAI_BUNDLE, else a 'pai' folder next to the running program, if present."""
    if os.environ.get("PAI_BUNDLE"):
        return Path(os.environ["PAI_BUNDLE"])
    for base in (Path(sys.argv[0]).resolve().parent, Path(sys.executable).resolve().parent):
        if (base / "pai" / "package.json").exists():
            return base / "pai"
    return None


def ensure(app_id=None, bundle_dir=None, timeout=180, fetch=False) -> dict:
    """Return host.json for a healthy host, installing from bundle_dir and starting it if needed."""
    bundle = Path(bundle_dir) if bundle_dir else default_bundle_dir()
    if bundle is None:
        info = read_host_file()
        if info and is_healthy(info):
            return info
    candidates = []
    if bundle is not None:
        candidates.append(bundle / EXE)  # the app's own copy installs/updates the shared store
    candidates.append(home() / "bin" / EXE)
    exe = next((c for c in candidates if c.exists()), None)
    if exe is None:
        raise HostUnavailable(
            "pai-host not found. Ship the 'pai' bundle with your app and pass bundle_dir=, "
            "or install P-AI once with 'pai-host install --bundle <dir>'.")
    cmd = [str(exe), "ensure", "--timeout", str(int(timeout))]
    if bundle is not None:
        cmd += ["--bundle", str(bundle)]
    if app_id:
        cmd += ["--app", app_id]
    if fetch:
        cmd += ["--fetch"]
    flags = 0x08000000 if os.name == "nt" else 0  # CREATE_NO_WINDOW
    try:
        r = subprocess.run(cmd, capture_output=True, text=True, timeout=timeout + 600 if fetch else timeout + 60,
                           creationflags=flags)
    except subprocess.TimeoutExpired:
        raise HostUnavailable("pai-host ensure timed out")
    if r.returncode != 0:
        raise HostUnavailable((r.stderr or r.stdout).strip() or f"pai-host exited with {r.returncode}")
    return json.loads(r.stdout)
