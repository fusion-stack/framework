//! The playground's version changes, the same ones as `workbench/php/app/Versioning`.

use fusion_stack::versioning::{LegacyHandler, VersionChange, document, legacy};
use serde_json::{Map, Value};

pub struct RenameCustomerNameToFullName;

impl VersionChange for RenameCustomerNameToFullName {
    fn description(&self) -> &str {
        "customer.name renamed to customer.full_name"
    }

    fn resources(&self) -> &[&'static str] {
        &["customers"]
    }

    fn transform_request(&self, payload: &mut Map<String, Value>) {
        let mut document = Value::Object(std::mem::take(payload));
        document::rename_attribute(&mut document, self.resources(), "name", "full_name");
        if let Value::Object(map) = document {
            *payload = map;
        }
    }

    fn transform_response(&self, document: &mut Value) {
        document::rename_attribute(document, self.resources(), "full_name", "name");
    }
}

pub struct AddCustomerOrdersEndpoint;

impl VersionChange for AddCustomerOrdersEndpoint {
    fn description(&self) -> &str {
        "Added GET /v1/customers/{customer}/orders"
    }

    fn added_routes(&self) -> &[&'static str] {
        &["GET /v1/customers/{customer}/orders"]
    }
}

pub struct RemoveOrderSummaryEndpoint;

impl VersionChange for RemoveOrderSummaryEndpoint {
    fn description(&self) -> &str {
        "Removed GET /v1/orders/{order}/summary; use GET /v1/orders/{order}"
    }

    fn removed_routes(&self) -> &[&'static str] {
        &["GET /v1/orders/{order}/summary"]
    }
}

pub struct RetireOrderReceiptForOlderVersions;

impl VersionChange for RetireOrderReceiptForOlderVersions {
    fn description(&self) -> &str {
        "GET /v1/orders/{order}/receipt is unavailable to versions before 2026-11-30.atlas"
    }

    fn unavailable_to_older_versions(&self) -> &[&'static str] {
        &["GET /v1/orders/{order}/receipt"]
    }
}

pub struct FreezeOrderInvoiceForOlderVersions;

impl VersionChange for FreezeOrderInvoiceForOlderVersions {
    fn description(&self) -> &str {
        "GET /v1/orders/{order}/invoice returns line items with tax instead of one amount"
    }

    fn legacy_handlers(&self) -> Vec<(&'static str, LegacyHandler)> {
        vec![(
            "GET /v1/orders/{order}/invoice",
            legacy(crate::api::legacy_order_invoice),
        )]
    }
}
