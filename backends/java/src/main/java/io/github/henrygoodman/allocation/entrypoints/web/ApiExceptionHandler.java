package io.github.henrygoodman.allocation.entrypoints.web;

import io.github.henrygoodman.allocation.domain.DuplicateBatch;
import io.github.henrygoodman.allocation.domain.OutOfStock;
import io.github.henrygoodman.allocation.service.ConcurrencyConflict;
import io.github.henrygoodman.allocation.service.InvalidSku;
import io.github.henrygoodman.allocation.service.StoreException;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.http.converter.HttpMessageNotReadableException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;

/** Maps domain and service exceptions to the status codes in the API contract. */
@RestControllerAdvice
class ApiExceptionHandler {

    @ExceptionHandler({
        InvalidSku.class, OutOfStock.class, DuplicateBatch.class, AllocationController.BadRequest.class
    })
    ResponseEntity<Map<String, String>> badRequest(RuntimeException e) {
        return error(HttpStatus.BAD_REQUEST, e.getMessage());
    }

    @ExceptionHandler(HttpMessageNotReadableException.class)
    ResponseEntity<Map<String, String>> unreadable(HttpMessageNotReadableException e) {
        return error(HttpStatus.BAD_REQUEST, "invalid JSON body");
    }

    @ExceptionHandler(ConcurrencyConflict.class)
    ResponseEntity<Map<String, String>> conflict(ConcurrencyConflict e) {
        return error(HttpStatus.CONFLICT, e.getMessage());
    }

    @ExceptionHandler(StoreException.class)
    ResponseEntity<Map<String, String>> storeFailure(StoreException e) {
        return error(HttpStatus.INTERNAL_SERVER_ERROR, "storage error: " + e.getMessage());
    }

    private static ResponseEntity<Map<String, String>> error(HttpStatus status, String message) {
        return ResponseEntity.status(status).body(Map.of("message", message));
    }
}
