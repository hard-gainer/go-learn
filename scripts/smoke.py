#!/usr/bin/env python3
"""Check the complete HTTP API against a running stack."""
import csv
import io
import json
import os
import uuid
from concurrent.futures import ThreadPoolExecutor
from urllib.error import HTTPError
from urllib.request import Request, urlopen


BASE = os.environ.get("GATEWAY_URL", "http://localhost:8080").rstrip("/")


def call(method, path, expected, *, data=None, token=None, content_type="application/json"):
    headers = {}
    if token:
        headers["Authorization"] = "Bearer " + token
    if data is not None:
        headers["Content-Type"] = content_type
        if isinstance(data, (dict, list)):
            data = json.dumps(data).encode("utf-8")
    try:
        response = urlopen(Request(BASE + path, data=data, headers=headers, method=method), timeout=20)
    except HTTPError as error:
        response = error
    with response:
        body = response.read().decode("utf-8")
        if response.status != expected:
            raise AssertionError(f"{method} {path}: expected {expected}, got {response.status} {body}")
        if response.headers.get_content_type() == "application/json":
            body = json.loads(body)
        return body, response.headers


def account():
    password = uuid.uuid4().hex
    credentials = {"email": f"smoke-{uuid.uuid4().hex}@example.com", "password": password}
    registered, _ = call("POST", "/auth/register", 201, data=credentials)
    call("POST", "/auth/register", 409, data=credentials)
    call("POST", "/auth/login", 401, data={**credentials, "password": "invalid"})
    session, _ = call("POST", "/auth/login", 200, data=credentials)
    assert session["user_id"] == registered["user_id"]
    return session["access_token"]


def main():
    ping, _ = call("GET", "/ping", 200)
    assert ping == "pong"
    call("GET", "/api/transactions", 401)
    call("POST", "/api/budgets", 401, token="bogus", data={})
    token, other = account(), account()

    call("POST", "/api/budgets", 400, token=token, data={"category": "food", "limit": 0})
    call("POST", "/api/budgets", 201, token=token, data={"category": "food", "limit": 120})
    call("PUT", "/api/budgets/food", 200, token=token, data={"limit": 100})
    call("POST", "/api/budgets", 201, token=token, data={"category": "unused", "limit": 40})
    call("POST", "/api/budgets", 201, token=other, data={"category": "food", "limit": 5})
    budgets, _ = call("GET", "/api/budgets", 200, token=other)
    assert budgets == [{"category": "food", "limit": 5}]

    expense = {"amount": 25, "category": "food", "description": "обед", "date": "2026-12-01"}
    call("POST", "/api/transactions", 400, token=token, data={**expense, "date": "2026-02-30"})
    request_id = str(uuid.uuid4())
    expense_with_id = {**expense, "request_id": request_id}

    def send_transaction():
        created, _ = call("POST", "/api/transactions", 201, token=token, data=expense_with_id)
        return created

    with ThreadPoolExecutor(max_workers=2) as executor:
        first = executor.submit(send_transaction)
        second = executor.submit(send_transaction)
        assert first.result()["id"] == second.result()["id"]
    call("POST", "/api/transactions", 409, token=token, data={**expense_with_id, "amount": 26})
    call("POST", "/api/transactions", 409, token=token, data={**expense, "amount": 80})
    call("POST", "/api/transactions", 409, token=other, data=expense)
    other_list, _ = call("GET", "/api/transactions", 200, token=other)
    assert other_list == []

    report_url = "/api/reports/summary?from=2026-12-01&to=2026-12-31"
    call("GET", "/api/reports/summary?from=2026-12-31&to=2026-12-01", 400, token=token)
    summary, headers = call("GET", report_url, 200, token=token)
    assert summary["total_expenses"] == 25 and headers["X-Cache"] == "MISS"
    assert summary["categories"] == [
        {"category": "food", "spent": 25, "budget": 100, "budget_used_percent": 25},
        {"category": "unused", "spent": 0, "budget": 40, "budget_used_percent": 0},
    ]
    cached, headers = call("GET", report_url, 200, token=token)
    assert cached == summary and headers["X-Cache"] == "HIT"
    empty, headers = call("GET", report_url, 200, token=other)
    assert empty["total_expenses"] == 0 and headers["X-Cache"] == "MISS"

    raw = 'amount,category,description,date\n20,travel,"metro, ticket",2026-12-05\nwrong,food,test,2026-12-10\n100,food,too much,2026-12-10\n'
    imported, _ = call("POST", "/api/transactions/import.csv", 200, token=token,
                       data=raw.encode(), content_type="text/csv")
    assert (imported["accepted"], imported["rejected"]) == (1, 2), imported
    assert imported["errors"] == [
        {"line": 3, "error": "invalid amount"}, {"line": 4, "error": "budget exceeded"},
    ], imported
    summary, headers = call("GET", report_url, 200, token=token)
    assert summary["total_expenses"] == 45 and headers["X-Cache"] == "MISS"
    assert any(row["category"] == "travel" and row["budget"] is None for row in summary["categories"])

    exported, headers = call("GET", "/api/transactions/export.csv", 200, token=token)
    assert headers.get_content_type() == "text/csv"
    assert "transactions.csv" in headers["Content-Disposition"]
    rows = list(csv.DictReader(io.StringIO(exported)))
    assert len(rows) == 2 and rows[0]["description"] == "metro, ticket", rows
    reimported, _ = call("POST", "/api/transactions/import.csv", 200, token=other,
                         data=exported.encode(), content_type="text/csv")
    assert (reimported["accepted"], reimported["rejected"]) == (1, 1)
    print("OK: Auth/JWT, PostgreSQL isolation, budget conflict, idempotency, Redis MISS/HIT, CSV and report")


if __name__ == "__main__":
    main()
