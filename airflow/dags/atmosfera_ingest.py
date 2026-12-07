"""Satu DAG per sumber. Airflow hanya menjadwalkan; logika ingestion ada di service Go."""
import os
import urllib.error
import urllib.request
from datetime import datetime, timedelta

from airflow import DAG
from airflow.operators.python import PythonOperator

BASE_URL = os.environ.get("ATMOSFERA_URL", "http://host.docker.internal:8056")
TOKEN = os.environ.get("INGEST_TOKEN", "")

# source -> (cron, past_days)
# OpenAQ dibatasi 60 req/menit; run dibuat tiap jam dengan past_days kecil agar murah.
# WAQI hanya memberi nilai terkini, jadi past_days diabaikan.
SOURCES = {
    "openmeteo": ("0 */3 * * *", 2),
    "openaq": ("15 * * * *", 1),
    "waqi": ("30 * * * *", 0),
}


def trigger(source: str, past_days: int, **_):
    req = urllib.request.Request(
        f"{BASE_URL}/api/ingest/{source}?past_days={past_days}",
        method="POST",
        headers={"X-Ingest-Token": TOKEN},
    )
    try:
        with urllib.request.urlopen(req, timeout=300) as r:
            print(r.read().decode())
    except urllib.error.HTTPError as e:
        raise RuntimeError(f"ingest {source} gagal: HTTP {e.code} {e.read().decode()}")


for source, (cron, past_days) in SOURCES.items():
    with DAG(
        dag_id=f"ingest_{source}",
        schedule=cron,
        start_date=datetime(2026, 12, 1),
        catchup=False,
        max_active_runs=1,
        default_args={"retries": 2, "retry_delay": timedelta(minutes=2)},
        tags=["atmosfera"],
    ) as dag:
        PythonOperator(
            task_id="ingest",
            python_callable=trigger,
            op_kwargs={"source": source, "past_days": past_days},
        )
    globals()[dag.dag_id] = dag
