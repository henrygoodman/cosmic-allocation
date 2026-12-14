package io.github.henrygoodman.allocation.entrypoints.web;

import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import org.springframework.http.MediaType;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * Serves the shared contract (../../api/openapi.yaml, copied onto the classpath by the build) and a
 * Swagger UI page for it.
 */
@RestController
class DocsController {
    private static final String DOCS_HTML = """
            <!DOCTYPE html>
            <html lang="en">
            <head>
              <meta charset="utf-8">
              <title>Allocation API (java)</title>
              <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
            </head>
            <body>
              <div id="swagger-ui"></div>
              <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js" crossorigin></script>
              <script>SwaggerUIBundle({ url: "/openapi.yaml", dom_id: "#swagger-ui" });</script>
            </body>
            </html>
            """;

    private final String spec = loadSpec(); // fails at startup, not on first request, if the build missed it

    @GetMapping(value = "/openapi.yaml", produces = "application/yaml")
    String openapiSpec() {
        return spec;
    }

    @GetMapping(value = "/docs", produces = MediaType.TEXT_HTML_VALUE)
    String docs() {
        return DOCS_HTML;
    }

    private static String loadSpec() {
        try (InputStream in = DocsController.class.getResourceAsStream("/api/openapi.yaml")) {
            if (in == null) {
                throw new IllegalStateException("api/openapi.yaml is not on the classpath; build with Maven");
            }
            return new String(in.readAllBytes(), StandardCharsets.UTF_8);
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }
}
