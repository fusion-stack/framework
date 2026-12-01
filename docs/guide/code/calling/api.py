"""Calls a Fusion Stack API with requests."""
import os
import time
import uuid

import requests

BASE_URL = os.environ.get("API_URL", "http://localhost:8000")

session = requests.Session()
session.headers.update({
    "Authorization": f"Bearer {os.environ['API_KEY']}",
    "Accept": "application/vnd.api+json",
    "Api-Version": "2026-11-30.atlas",
})


class ApiError(Exception):
    def __init__(self, status, errors):
        super().__init__(errors[0]["detail"])
        self.status = status
        self.errors = errors
        self.code = errors[0]["code"]
        self.request_id = errors[0].get("meta", {}).get("request_id")


def api(method, path, json=None, idempotency_key=None):
    headers = {"Content-Type": "application/vnd.api+json"} if json is not None else {}
    if idempotency_key:
        headers["Idempotency-Key"] = idempotency_key

    for attempt in range(3):
        response = session.request(method, BASE_URL + path if path.startswith("/") else path, json=json, headers=headers)
        # Rate limited: wait as long as the API says, then try again.
        if response.status_code == 429 and attempt < 2:
            time.sleep(int(response.headers["Retry-After"]))
            continue
        break

    if not response.ok:
        raise ApiError(response.status_code, response.json()["errors"])

    return response.json() if response.content else None


def all_orders(params=""):
    """Every order, following the next links page by page."""
    url = f"/v1/orders?page[size]=100{params}"
    while url:
        page = api("GET", url)
        yield from page["data"]
        url = page["links"]["next"]


if __name__ == "__main__":
    for order in all_orders("&filter[status]=paid"):
        print(order["id"], order["attributes"]["reference"], order["attributes"]["total_cents"])

    # The same key on every retry of this order, so it is created once.
    key = str(uuid.uuid4())
    order = api("POST", "/v1/orders", idempotency_key=key, json={"data": {
        "type": "orders",
        "attributes": {"total_cents": 4999, "currency": "GBP"},
        "relationships": {"customer": {"data": {"type": "customers", "id": "1"}}},
    }})["data"]
    print("created", order["id"])

    try:
        api("GET", "/v1/orders/999999")
    except ApiError as error:
        print(error.status, error.code, error.request_id)
