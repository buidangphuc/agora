FROM python:3.12-alpine AS base
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY langfuse_setup ./langfuse_setup
COPY evaluators ./evaluators
COPY datasets ./datasets
COPY prompts ./prompts
RUN adduser -S -D -H -u 1001 app
USER 1001

FROM base AS job
ENTRYPOINT ["python", "-m", "langfuse_setup"]
CMD ["bootstrap"]
