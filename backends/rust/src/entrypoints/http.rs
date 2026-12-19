//! HTTP entrypoint (axum). Translates JSON to service calls and errors to status codes; no
//! business logic here. The contract is ../../api/openapi.yaml, compiled into the binary and served
//! at /openapi.yaml, with Swagger UI at /docs.

use axum::extract::rejection::JsonRejection;
use axum::extract::State;
use axum::http::{header, StatusCode};
use axum::response::{Html, IntoResponse, Response};
use axum::routing::{get, post};
use axum::{Json, Router};
use chrono::NaiveDate;
use serde::Deserialize;
use serde_json::{json, Value};

use crate::service::views::{AllocationView, BatchView, ProductView, Views};
use crate::service::{self, ServiceError, StoreError, UnitOfWorkFactory};

/// The store is both the write side (units of work) and the read side (views).
pub fn router<S: UnitOfWorkFactory + Views>(store: S) -> Router {
    Router::new()
        .route("/health", get(health))
        .route("/openapi.yaml", get(openapi_spec))
        .route("/docs", get(docs))
        .route("/products", get(list_products::<S>))
        .route("/batches", get(list_batches::<S>).post(add_batch::<S>))
        .route("/allocate", post(allocate::<S>))
        .route("/allocations", get(list_allocations::<S>))
        .with_state(store)
}

/// The shared contract, embedded at compile time (path is relative to this file).
const OPENAPI_SPEC: &str = include_str!("../../../../api/openapi.yaml");

/// Swagger UI from a CDN, pointed at the embedded spec.
const DOCS_HTML: &str = r##"<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Allocation API (rust)</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js" crossorigin></script>
  <script>SwaggerUIBundle({ url: "/openapi.yaml", dom_id: "#swagger-ui" });</script>
</body>
</html>
"##;

#[derive(Deserialize)]
struct AddBatchRequest {
    #[serde(rename = "ref")]
    reference: String,
    sku: String,
    qty: u32,
    eta: Option<NaiveDate>,
}

#[derive(Deserialize)]
struct AllocateRequest {
    orderid: String,
    sku: String,
    qty: u32,
}

pub struct ApiError(StatusCode, String);

impl IntoResponse for ApiError {
    fn into_response(self) -> Response {
        (self.0, Json(json!({ "message": self.1 }))).into_response()
    }
}

impl From<ServiceError> for ApiError {
    fn from(e: ServiceError) -> Self {
        let status = match &e {
            ServiceError::InvalidSku(_)
            | ServiceError::OutOfStock(_)
            | ServiceError::DuplicateBatch(_)
            | ServiceError::Store(StoreError::DuplicateBatch(_)) => StatusCode::BAD_REQUEST,
            ServiceError::Store(StoreError::Conflict(_)) => StatusCode::CONFLICT,
            ServiceError::Store(StoreError::Backend(_)) => StatusCode::INTERNAL_SERVER_ERROR,
        };
        ApiError(status, e.to_string())
    }
}

impl From<JsonRejection> for ApiError {
    fn from(e: JsonRejection) -> Self {
        ApiError(StatusCode::BAD_REQUEST, e.body_text())
    }
}

async fn health() -> Json<Value> {
    Json(json!({ "status": "ok", "backend": "rust" }))
}

async fn openapi_spec() -> impl IntoResponse {
    ([(header::CONTENT_TYPE, "application/yaml")], OPENAPI_SPEC)
}

async fn docs() -> Html<&'static str> {
    Html(DOCS_HTML)
}

async fn list_products<V: Views>(
    State(views): State<V>,
) -> Result<Json<Vec<ProductView>>, ApiError> {
    Ok(Json(views.products().await.map_err(ServiceError::from)?))
}

async fn list_batches<V: Views>(State(views): State<V>) -> Result<Json<Vec<BatchView>>, ApiError> {
    Ok(Json(views.batches().await.map_err(ServiceError::from)?))
}

async fn list_allocations<V: Views>(
    State(views): State<V>,
) -> Result<Json<Vec<AllocationView>>, ApiError> {
    Ok(Json(views.allocations().await.map_err(ServiceError::from)?))
}

async fn add_batch<F: UnitOfWorkFactory>(
    State(uows): State<F>,
    body: Result<Json<AddBatchRequest>, JsonRejection>,
) -> Result<StatusCode, ApiError> {
    let Json(req) = body?;
    service::add_batch(&uows, &req.reference, &req.sku, req.qty, req.eta).await?;
    Ok(StatusCode::CREATED)
}

async fn allocate<F: UnitOfWorkFactory>(
    State(uows): State<F>,
    body: Result<Json<AllocateRequest>, JsonRejection>,
) -> Result<(StatusCode, Json<Value>), ApiError> {
    let Json(req) = body?;
    if req.qty == 0 {
        return Err(ApiError(
            StatusCode::BAD_REQUEST,
            "qty must be at least 1".into(),
        ));
    }
    let batchref = service::allocate(&uows, &req.orderid, &req.sku, req.qty).await?;
    Ok((StatusCode::CREATED, Json(json!({ "batchref": batchref }))))
}

#[cfg(test)]
mod tests {
    use axum::body::Body;
    use axum::http::Request;
    use http_body_util::BodyExt;
    use tower::ServiceExt;

    use super::*;
    use crate::adapters::memory::InMemoryStore;

    async fn post(app: &Router, uri: &str, body: Value) -> (StatusCode, Value) {
        let req = Request::post(uri)
            .header("content-type", "application/json")
            .body(Body::from(body.to_string()));
        let res = app.clone().oneshot(req.unwrap()).await.unwrap();
        let status = res.status();
        let bytes = res.into_body().collect().await.unwrap().to_bytes();
        (
            status,
            serde_json::from_slice(&bytes).unwrap_or(Value::Null),
        )
    }

    #[tokio::test]
    async fn serves_spec_and_docs() {
        let app = router(InMemoryStore::default());
        for (uri, content_type, needle) in [
            ("/openapi.yaml", "application/yaml", "title: Allocation API"),
            ("/docs", "text/html; charset=utf-8", "swagger-ui"),
        ] {
            let req = Request::get(uri).body(Body::empty()).unwrap();
            let res = app.clone().oneshot(req).await.unwrap();
            assert_eq!(res.status(), StatusCode::OK, "{uri}");
            assert_eq!(res.headers()[header::CONTENT_TYPE], content_type, "{uri}");
            let bytes = res.into_body().collect().await.unwrap().to_bytes();
            assert!(String::from_utf8_lossy(&bytes).contains(needle), "{uri}");
        }
    }

    #[tokio::test]
    async fn views_show_stock_and_allocations() {
        let app = router(InMemoryStore::default());
        let get = |uri: &'static str| {
            let app = app.clone();
            async move {
                let req = Request::get(uri).body(Body::empty()).unwrap();
                let res = app.oneshot(req).await.unwrap();
                assert_eq!(res.status(), StatusCode::OK, "{uri}");
                let bytes = res.into_body().collect().await.unwrap().to_bytes();
                serde_json::from_slice::<Value>(&bytes).unwrap()
            }
        };
        assert_eq!(get("/products").await, json!([]));
        for batch in [
            json!({"ref": "late", "sku": "LAMP", "qty": 10, "eta": "2030-01-15"}),
            json!({"ref": "now", "sku": "LAMP", "qty": 5, "eta": null}),
        ] {
            post(&app, "/batches", batch).await;
        }
        post(
            &app,
            "/allocate",
            json!({"orderid": "o1", "sku": "LAMP", "qty": 3}),
        )
        .await;

        assert_eq!(
            get("/products").await,
            json!([{"sku": "LAMP", "instock": 2, "incoming": 10}])
        );
        assert_eq!(
            get("/batches").await,
            json!([
                {"ref": "now", "sku": "LAMP", "qty": 5, "available": 2, "eta": null},
                {"ref": "late", "sku": "LAMP", "qty": 10, "available": 10, "eta": "2030-01-15"},
            ])
        );
        assert_eq!(
            get("/allocations").await,
            json!([{"orderid": "o1", "sku": "LAMP", "qty": 3, "batchref": "now"}])
        );
    }

    #[tokio::test]
    async fn happy_path_and_errors() {
        let app = router(InMemoryStore::default());
        let (s, _) = post(
            &app,
            "/batches",
            json!({"ref": "b1", "sku": "LAMP", "qty": 5, "eta": null}),
        )
        .await;
        assert_eq!(s, StatusCode::CREATED);
        let (s, body) = post(
            &app,
            "/allocate",
            json!({"orderid": "o1", "sku": "LAMP", "qty": 3}),
        )
        .await;
        assert_eq!((s, body), (StatusCode::CREATED, json!({"batchref": "b1"})));
        let (s, body) = post(
            &app,
            "/allocate",
            json!({"orderid": "o2", "sku": "LAMP", "qty": 3}),
        )
        .await;
        assert_eq!(
            (s, body["message"].as_str()),
            (StatusCode::BAD_REQUEST, Some("Out of stock for sku LAMP"))
        );
        let (s, body) = post(
            &app,
            "/allocate",
            json!({"orderid": "o3", "sku": "NOPE", "qty": 1}),
        )
        .await;
        assert_eq!(
            (s, body["message"].as_str()),
            (StatusCode::BAD_REQUEST, Some("Invalid sku NOPE"))
        );
        let (s, _) = post(
            &app,
            "/allocate",
            json!({"orderid": "o4", "sku": "LAMP", "qty": -1}),
        )
        .await;
        assert_eq!(s, StatusCode::BAD_REQUEST);
    }
}
