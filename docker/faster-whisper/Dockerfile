# faster-whisper sidecar with a go-whisper-compatible HTTP front for Squelch.
# Prefer this on CPU hosts without AVX (stock go-whisper SIGILLs there).
FROM python:3.11-slim-bookworm

RUN apt-get update && apt-get install -y --no-install-recommends ffmpeg \
    && rm -rf /var/lib/apt/lists/*

RUN pip install --no-cache-dir faster-whisper==1.1.1

WORKDIR /app
COPY server.py /app/server.py

ENV HF_HOME=/data/huggingface \
    WHISPER_MODEL=small.en \
    WHISPER_DEVICE=cpu \
    WHISPER_COMPUTE_TYPE=int8 \
    WHISPER_BEAM_SIZE=5 \
    PYTHONUNBUFFERED=1 \
    FASTER_WHISPER_VERSION=1.1.1

VOLUME ["/data"]
EXPOSE 8081
CMD ["python", "/app/server.py"]
