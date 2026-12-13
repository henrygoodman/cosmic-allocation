package io.github.henrygoodman.allocation.entrypoints.web;

import com.fasterxml.jackson.annotation.JsonProperty;
import io.github.henrygoodman.allocation.service.AllocationService;
import java.time.LocalDate;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

/** HTTP entrypoint: JSON in, service call, JSON out. Contract: ../../api/openapi.yaml. */
@RestController
class AllocationController {
    record AddBatchRequest(@JsonProperty("ref") String reference, String sku, Integer qty, LocalDate eta) {}

    record AllocateRequest(String orderid, String sku, Integer qty) {}

    private final AllocationService service;

    AllocationController(AllocationService service) { // constructor injection, no @Autowired needed
        this.service = service;
    }

    @GetMapping("/health")
    Map<String, String> health() {
        return Map.of("status", "ok", "backend", "java");
    }

    @PostMapping("/batches")
    @ResponseStatus(HttpStatus.CREATED)
    void addBatch(@RequestBody AddBatchRequest req) {
        require(req.reference() != null && req.sku() != null && req.qty() != null, "ref, sku and qty are required");
        require(req.qty() >= 0, "qty must not be negative");
        service.addBatch(req.reference(), req.sku(), req.qty(), req.eta());
    }

    @PostMapping("/allocate")
    @ResponseStatus(HttpStatus.CREATED)
    Map<String, String> allocate(@RequestBody AllocateRequest req) {
        require(req.orderid() != null && req.sku() != null && req.qty() != null, "orderid, sku and qty are required");
        require(req.qty() >= 1, "qty must be at least 1");
        return Map.of("batchref", service.allocate(req.orderid(), req.sku(), req.qty()));
    }

    private static void require(boolean ok, String message) {
        if (!ok) {
            throw new BadRequest(message);
        }
    }

    static class BadRequest extends RuntimeException {
        BadRequest(String message) {
            super(message);
        }
    }
}
