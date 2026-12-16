package io.github.henrygoodman.allocation.entrypoints.web;

import static org.assertj.core.api.Assertions.assertThat;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.test.context.SpringBootTest;

/** Boots the whole app (in-memory store) on a random port and talks HTTP to it. */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT, properties = "allocation.store=memory")
class AllocationApiTest {
    @Value("${local.server.port}")
    int port;

    private final HttpClient http = HttpClient.newHttpClient();

    private HttpResponse<String> post(String path, String json) throws Exception {
        HttpRequest req = HttpRequest.newBuilder(URI.create("http://localhost:" + port + path))
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(json))
                .build();
        return http.send(req, HttpResponse.BodyHandlers.ofString());
    }

    private HttpResponse<String> get(String path) throws Exception {
        HttpRequest req = HttpRequest.newBuilder(URI.create("http://localhost:" + port + path)).GET().build();
        return http.send(req, HttpResponse.BodyHandlers.ofString());
    }

    @Test
    void servesSpecAndDocs() throws Exception {
        HttpResponse<String> spec = get("/openapi.yaml");
        assertThat(spec.statusCode()).isEqualTo(200);
        assertThat(spec.headers().firstValue("Content-Type")).hasValueSatisfying(ct -> assertThat(ct).startsWith("application/yaml"));
        assertThat(spec.body()).contains("title: Allocation API");

        HttpResponse<String> docs = get("/docs");
        assertThat(docs.statusCode()).isEqualTo(200);
        assertThat(docs.headers().firstValue("Content-Type")).hasValueSatisfying(ct -> assertThat(ct).startsWith("text/html"));
        assertThat(docs.body()).contains("swagger-ui");
    }

    @Test
    void viewsShowStockAndAllocations() throws Exception {
        // The store is shared with the other tests, so use a SKU of our own and look for its rows.
        post("/batches", "{\"ref\":\"late\",\"sku\":\"DESK\",\"qty\":10,\"eta\":\"2030-01-15\"}");
        post("/batches", "{\"ref\":\"now\",\"sku\":\"DESK\",\"qty\":5,\"eta\":null}");
        post("/allocate", "{\"orderid\":\"d1\",\"sku\":\"DESK\",\"qty\":3}");

        assertThat(get("/products").body()).contains("{\"sku\":\"DESK\",\"instock\":2,\"incoming\":10}");
        assertThat(get("/batches").body()).contains(
                "{\"ref\":\"now\",\"sku\":\"DESK\",\"qty\":5,\"available\":2,\"eta\":null},"
                        + "{\"ref\":\"late\",\"sku\":\"DESK\",\"qty\":10,\"available\":10,\"eta\":\"2030-01-15\"}");
        assertThat(get("/allocations").body())
                .contains("{\"orderid\":\"d1\",\"sku\":\"DESK\",\"qty\":3,\"batchref\":\"now\"}");
    }

    @Test
    void happyPathAndErrors() throws Exception {
        assertThat(post("/batches", "{\"ref\":\"b1\",\"sku\":\"LAMP\",\"qty\":5,\"eta\":null}").statusCode())
                .isEqualTo(201);

        HttpResponse<String> ok = post("/allocate", "{\"orderid\":\"o1\",\"sku\":\"LAMP\",\"qty\":3}");
        assertThat(ok.statusCode()).isEqualTo(201);
        assertThat(ok.body()).isEqualTo("{\"batchref\":\"b1\"}");

        HttpResponse<String> out = post("/allocate", "{\"orderid\":\"o2\",\"sku\":\"LAMP\",\"qty\":3}");
        assertThat(out.statusCode()).isEqualTo(400);
        assertThat(out.body()).contains("Out of stock for sku LAMP");

        HttpResponse<String> bad = post("/allocate", "{\"orderid\":\"o3\",\"sku\":\"NOPE\",\"qty\":1}");
        assertThat(bad.statusCode()).isEqualTo(400);
        assertThat(bad.body()).contains("Invalid sku NOPE");

        assertThat(post("/allocate", "{\"orderid\":\"o4\",\"sku\":\"LAMP\",\"qty\":0}").statusCode()).isEqualTo(400);
        assertThat(post("/allocate", "not json").statusCode()).isEqualTo(400);
    }
}
