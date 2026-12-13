package io.github.henrygoodman.allocation.adapters.jdbc;

import io.github.henrygoodman.allocation.service.ConcurrencyConflict;
import io.github.henrygoodman.allocation.service.ProductRepository;
import io.github.henrygoodman.allocation.service.StoreException;
import io.github.henrygoodman.allocation.service.UnitOfWork;
import java.sql.Connection;
import java.sql.SQLException;

final class JdbcUnitOfWork implements UnitOfWork {
    private static final String UNIQUE_VIOLATION = "23505";

    private final Connection connection;
    private final JdbcProductRepository products;
    private boolean committed;

    JdbcUnitOfWork(Connection connection) {
        this.connection = connection;
        this.products = new JdbcProductRepository(connection);
    }

    @Override
    public ProductRepository products() {
        return products;
    }

    @Override
    public void commit() {
        try {
            products.saveAll();
            connection.commit();
            committed = true;
        } catch (SQLException e) {
            if (UNIQUE_VIOLATION.equals(e.getSQLState())) {
                throw new ConcurrencyConflict("(unique key) " + e.getMessage());
            }
            throw new StoreException("commit failed", e);
        }
    }

    @Override
    public void close() {
        try (connection) {
            if (!committed) {
                connection.rollback();
            }
        } catch (SQLException e) {
            throw new StoreException("rollback failed", e);
        }
    }
}
