package io.github.henrygoodman.allocation.entrypoints.web;

import io.github.henrygoodman.allocation.service.Views;
import java.util.List;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

/** Read endpoints: each returns a view as a JSON array. Writes are in {@link AllocationController}. */
@RestController
class ViewsController {
    private final Views views;

    ViewsController(Views views) {
        this.views = views;
    }

    @GetMapping("/products")
    List<Views.ProductView> products() {
        return views.products();
    }

    @GetMapping("/batches")
    List<Views.BatchView> batches() {
        return views.batches();
    }

    @GetMapping("/allocations")
    List<Views.AllocationView> allocations() {
        return views.allocations();
    }
}
