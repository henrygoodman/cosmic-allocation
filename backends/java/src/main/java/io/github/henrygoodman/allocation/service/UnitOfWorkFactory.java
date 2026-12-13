package io.github.henrygoodman.allocation.service;

/** Port: starts units of work. The one dependency the service layer receives. */
@FunctionalInterface
public interface UnitOfWorkFactory {
    UnitOfWork begin();
}
