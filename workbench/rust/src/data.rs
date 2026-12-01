//! The playground's customers and orders, kept in memory: the playground has no database, and
//! restarting it resets nothing.

use serde_json::{Value, json};

pub struct Customer {
    pub id: u64,
    pub full_name: &'static str,
    pub email: &'static str,
}

pub struct Order {
    pub id: u64,
    pub customer_id: u64,
    pub reference: &'static str,
    pub status: &'static str,
    pub total_cents: u64,
}

const CREATED_AT: &str = "2026-11-30T09:00:00.000000Z";

pub static CUSTOMERS: [Customer; 3] = [
    Customer {
        id: 1,
        full_name: "Delores Crooks",
        email: "delores@example.org",
    },
    Customer {
        id: 2,
        full_name: "Marcus Webb",
        email: "marcus@example.org",
    },
    Customer {
        id: 3,
        full_name: "Priya Shah",
        email: "priya@example.org",
    },
];

pub static ORDERS: [Order; 5] = [
    Order {
        id: 1,
        customer_id: 1,
        reference: "ORD-UYVQVEWX",
        status: "shipped",
        total_cents: 2305,
    },
    Order {
        id: 2,
        customer_id: 1,
        reference: "ORD-KC2QXTVP",
        status: "paid",
        total_cents: 30_831,
    },
    Order {
        id: 3,
        customer_id: 2,
        reference: "ORD-H7PLM2QA",
        status: "pending",
        total_cents: 1299,
    },
    Order {
        id: 4,
        customer_id: 3,
        reference: "ORD-ZX81NBRT",
        status: "cancelled",
        total_cents: 4550,
    },
    Order {
        id: 5,
        customer_id: 3,
        reference: "ORD-Q4WEJ9DK",
        status: "paid",
        total_cents: 18_000,
    },
];

pub fn customer(id: u64) -> Option<&'static Customer> {
    CUSTOMERS.iter().find(|customer| customer.id == id)
}

pub fn order(id: u64) -> Option<&'static Order> {
    ORDERS.iter().find(|order| order.id == id)
}

impl Customer {
    pub fn resource(&self) -> Value {
        json!({
            "id": self.id.to_string(),
            "type": "customers",
            "attributes": { "full_name": self.full_name, "email": self.email, "created_at": CREATED_AT },
        })
    }
}

impl Order {
    pub fn resource(&self) -> Value {
        json!({
            "id": self.id.to_string(),
            "type": "orders",
            "attributes": {
                "reference": self.reference,
                "status": self.status,
                "total_cents": self.total_cents,
                "currency": "GBP",
                "created_at": CREATED_AT,
            },
        })
    }
}
