#!/usr/bin/env python3
"""go-whisper-compatible front for faster-whisper.

Squelch posts multipart audio to /api/whisper/transcribe (often chunked).
Admin probes GET /api/whisper/model and may download/delete models.

This sidecar identifies as faster-whisper so Admin can show the real engine
and CT2 catalogue. Set WHISPER_MODEL for the default weights; CPU int8 is
the default for hosts without AVX/GPU.
"""

from __future__ import annotations

import cgi
import json
import logging
import os
import re
import shutil
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from io import BytesIO
from pathlib import Path

from faster_whisper import WhisperModel
from faster_whisper.utils import download_model

log = logging.getLogger("squelch-faster-whisper")

MODEL_NAME = (os.environ.get("WHISPER_MODEL") or "small.en").strip()
DEVICE = os.environ.get("WHISPER_DEVICE", "cpu")
COMPUTE = os.environ.get("WHISPER_COMPUTE_TYPE", "int8")
BEAM_SIZE = max(1, int(os.environ.get("WHISPER_BEAM_SIZE", "5")))
INITIAL_PROMPT = (os.environ.get("WHISPER_INITIAL_PROMPT") or "").strip()
VERSION = os.environ.get("FASTER_WHISPER_VERSION", "1.1.1")
HF_HOME = Path(os.environ.get("HF_HOME") or (Path.home() / ".cache" / "huggingface"))

LOCK = threading.Lock()
ACTIVE: str = MODEL_NAME
MODELS: dict[str, WhisperModel] = {}

MODEL_ID_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$")


def hub_dir() -> Path:
    return HF_HOME / "hub"


def cached_model_ids() -> list[str]:
    root = hub_dir()
    if not root.is_dir():
        return []
    out: list[str] = []
    for entry in sorted(root.iterdir()):
        name = entry.name
        if not name.startswith("models--Systran--faster-whisper-"):
            continue
        mid = name.removeprefix("models--Systran--faster-whisper-")
        if mid:
            out.append(mid)
    return out


def model_obj(model_id: str) -> dict:
    return {
        "id": model_id,
        "object": "model",
        "path": "faster-whisper",
        "owned_by": "faster-whisper",
    }


def model_list_payload() -> dict:
    ids = list(dict.fromkeys([ACTIVE, *cached_model_ids(), *MODELS.keys()]))
    return {
        "object": "list",
        "engine": "faster-whisper",
        "capabilities": ["download", "delete", "manage"],
        "models": [model_obj(i) for i in ids if i],
    }


def get_model(model_id: str) -> WhisperModel:
    with LOCK:
        if model_id in MODELS:
            return MODELS[model_id]
        log.info("loading model=%s device=%s compute=%s", model_id, DEVICE, COMPUTE)
        m = WhisperModel(model_id, device=DEVICE, compute_type=COMPUTE)
        MODELS[model_id] = m
        global ACTIVE
        ACTIVE = model_id
        log.info("model ready id=%s", model_id)
        return m


def read_chunked(rfile) -> bytes:
    out = bytearray()
    while True:
        line = rfile.readline()
        if not line:
            break
        size = int(line.split(b";", 1)[0].strip() or b"0", 16)
        if size == 0:
            while True:
                trailer = rfile.readline()
                if trailer in (b"\r\n", b"\n", b""):
                    break
            break
        chunk = rfile.read(size)
        if len(chunk) != size:
            raise ValueError(f"short chunk: wanted {size} got {len(chunk)}")
        out += chunk
        crlf = rfile.read(2)
        if crlf not in (b"\r\n", b"\n"):
            raise ValueError("chunk missing CRLF")
    return bytes(out)


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    server_version = f"faster-whisper/{VERSION}"

    def log_message(self, fmt: str, *args) -> None:
        log.info("%s - %s", self.address_string(), fmt % args)

    def _send(self, code: int, payload: dict | list) -> None:
        body = json.dumps(payload).encode()
        self.send_response(code)
        self.send_header("Server", self.server_version)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def _read_body(self) -> bytes:
        transfer = (self.headers.get("Transfer-Encoding") or "").lower()
        if "chunked" in transfer:
            return read_chunked(self.rfile)
        length = int(self.headers.get("Content-Length") or "0")
        return self.rfile.read(length)

    def do_GET(self) -> None:  # noqa: N802
        path = self.path.split("?", 1)[0].rstrip("/")
        if path == "/api/whisper/model":
            self._send(200, model_list_payload())
            return
        if path.startswith("/api/whisper/model/"):
            mid = path.rsplit("/", 1)[-1]
            known = {ACTIVE, *cached_model_ids(), *MODELS.keys()}
            # Compat: accept a stale ggml-* id and still describe the live model.
            if mid in known or mid.startswith("ggml-"):
                self._send(200, model_obj(ACTIVE if mid.startswith("ggml-") else mid))
                return
            self._send(404, {"object": "error", "code": 404, "reason": "Not Found"})
            return
        self._send(404, {"object": "error", "code": 404, "reason": "Not Found"})

    def do_DELETE(self) -> None:  # noqa: N802
        path = self.path.split("?", 1)[0].rstrip("/")
        if not path.startswith("/api/whisper/model/"):
            self._send(404, {"object": "error", "code": 404, "reason": "Not Found"})
            return
        mid = path.rsplit("/", 1)[-1]
        if not MODEL_ID_RE.match(mid):
            self._send(400, {"object": "error", "code": 400, "reason": "invalid model id"})
            return
        if mid == ACTIVE:
            self._send(409, {"object": "error", "code": 409, "reason": "model in use"})
            return
        with LOCK:
            MODELS.pop(mid, None)
        cache = hub_dir() / f"models--Systran--faster-whisper-{mid}"
        if cache.exists():
            shutil.rmtree(cache, ignore_errors=True)
        self.send_response(204)
        self.send_header("Server", self.server_version)
        self.end_headers()

    def do_POST(self) -> None:  # noqa: N802
        path = self.path.split("?", 1)[0].rstrip("/")
        try:
            body = self._read_body()
        except Exception as exc:
            log.exception("read body failed")
            self._send(400, {"object": "error", "code": 400, "reason": str(exc)})
            return
        if path == "/api/whisper/model":
            self._download(body)
            return
        if path != "/api/whisper/transcribe":
            self._send(404, {"object": "error", "code": 404, "reason": "Not Found"})
            return
        try:
            self._transcribe(body)
        except Exception as exc:
            log.exception("transcribe failed")
            self._send(500, {"object": "error", "code": 500, "reason": str(exc)})

    def _download(self, body: bytes) -> None:
        try:
            req = json.loads(body.decode() or "{}")
        except json.JSONDecodeError:
            self._send(400, {"object": "error", "code": 400, "reason": "invalid JSON"})
            return
        model = str(req.get("model") or "").strip()
        model = model.removesuffix(".bin")
        if model.startswith("ggml-"):
            model = model.removeprefix("ggml-")
        if not MODEL_ID_RE.match(model):
            self._send(400, {"object": "error", "code": 400, "reason": "invalid model id"})
            return

        want_sse = "text/event-stream" in (self.headers.get("Accept") or "")
        if want_sse:
            self.send_response(200)
            self.send_header("Server", self.server_version)
            self.send_header("Content-Type", "text/event-stream")
            self.send_header("Cache-Control", "no-cache")
            self.end_headers()

            def write_event(event: str, data: dict | str) -> None:
                payload = data if isinstance(data, str) else json.dumps(data)
                self.wfile.write(f"event: {event}\ndata: {payload}\n\n".encode())
                self.wfile.flush()

            try:
                write_event("progress", {"current": 1, "total": 100, "percent": 1})
                download_model(model)
                write_event("progress", {"current": 100, "total": 100, "percent": 100})
                write_event("done", model_obj(model))
            except Exception as exc:
                log.exception("download failed model=%s", model)
                write_event("error", str(exc))
            return

        try:
            download_model(model)
            self._send(200, [model_obj(model)])
        except Exception as exc:
            log.exception("download failed model=%s", model)
            self._send(500, {"object": "error", "code": 500, "reason": str(exc)})

    def _transcribe(self, body: bytes) -> None:
        form = cgi.FieldStorage(
            fp=BytesIO(body),
            headers=self.headers,
            environ={
                "REQUEST_METHOD": "POST",
                "CONTENT_TYPE": self.headers.get("Content-Type", ""),
                "CONTENT_LENGTH": str(len(body)),
            },
        )
        audio = form["audio"] if "audio" in form else None
        if audio is None or not getattr(audio, "file", None):
            self._send(400, {"object": "error", "code": 400, "reason": "missing audio"})
            return
        raw = audio.file.read()
        if isinstance(raw, str):
            raw = raw.encode("latin-1")
        filename = getattr(audio, "filename", None) or "audio.wav"
        suffix = Path(filename).suffix or ".wav"
        language = "en"
        if "language" in form:
            got = form.getfirst("language") or ""
            if got.lower() in {"en", "english", "en-us"}:
                language = "en"
            elif got:
                language = got
        want = ACTIVE
        if "model" in form:
            mid = (form.getfirst("model") or "").strip().removesuffix(".bin")
            if mid.startswith("ggml-"):
                mid = mid.removeprefix("ggml-")
            if mid and MODEL_ID_RE.match(mid):
                want = mid
        log.info("audio %s bytes=%d model=%s", filename, len(raw), want)
        started = time.monotonic()
        with tempfile.NamedTemporaryFile(suffix=suffix, delete=False) as tmp:
            tmp.write(raw)
            tmp_path = tmp.name
        try:
            opts: dict = {
                "language": language,
                "beam_size": BEAM_SIZE,
                "vad_filter": True,
            }
            if INITIAL_PROMPT:
                opts["initial_prompt"] = INITIAL_PROMPT
            segments, info = get_model(want).transcribe(tmp_path, **opts)
            segs = []
            for s in segments:
                if not s.text or not s.text.strip():
                    continue
                segs.append(
                    {
                        "start": float(s.start),
                        "end": float(s.end),
                        "text": s.text.strip(),
                    }
                )
            log.info(
                "transcribed %s audio=%.1fs segments=%d elapsed=%.2fs",
                filename,
                getattr(info, "duration", 0.0) or 0.0,
                len(segs),
                time.monotonic() - started,
            )
            self._send(
                200,
                {
                    "object": "transcription",
                    "language": getattr(info, "language", language) or language,
                    "segments": segs,
                },
            )
        finally:
            Path(tmp_path).unlink(missing_ok=True)


def main() -> None:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    get_model(MODEL_NAME)
    server = ThreadingHTTPServer(("0.0.0.0", 8081), Handler)
    log.info(
        "listening on 0.0.0.0:8081 engine=faster-whisper model=%s beam=%d",
        MODEL_NAME,
        BEAM_SIZE,
    )
    server.serve_forever()


if __name__ == "__main__":
    main()
