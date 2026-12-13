package io.github.henrygoodman.allocation.service;

/** A storage failure that the service layer cannot handle (connection lost, bad SQL, ...). */
public class StoreException extends RuntimeException {
    public StoreException(String message, Throwable cause) {
        super(message, cause);
    }
}
