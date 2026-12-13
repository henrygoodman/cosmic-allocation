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
