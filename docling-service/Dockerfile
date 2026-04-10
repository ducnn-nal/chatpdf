FROM python:3.11-slim

# System deps: libGL for OpenCV, curl for healthcheck
RUN apt-get update && apt-get install -y --no-install-recommends \
    libgl1 \
    libglib2.0-0 \
    poppler-utils \
    curl \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY requirements.txt .

# Install torch + torchvision from the CPU-only index (same version → NMS ops match),
# then install the remaining deps. Two --index-url flags can't be combined in one call,
# so we install torch/torchvision first and then let pip find docling's other deps on PyPI.
RUN pip install --no-cache-dir torch torchvision --index-url https://download.pytorch.org/whl/cpu \
 && pip install --no-cache-dir -r requirements.txt

COPY main.py .

# Models are downloaded on first request and cached via the hf_cache volume
# defined in docker-compose.yml (HF_HOME=/root/.cache/huggingface).

EXPOSE 5555
CMD ["uvicorn", "main:app", "--host", "0.0.0.0", "--port", "5555"]
