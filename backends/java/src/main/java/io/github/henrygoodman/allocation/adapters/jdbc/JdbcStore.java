package io.github.henrygoodman.allocation.adapters.jdbc;

import io.github.henrygoodman.allocation.service.StoreException;
import io.github.henrygoodman.allocation.service.UnitOfWork;
import io.github.henrygoodman.allocation.service.UnitOfWorkFactory;
import java.sql.Connection;
import java.sql.SQLException;
import javax.sql.DataSource;

/** JDBC adapter: one connection and one transaction per unit of work. */
public final class JdbcStore implements UnitOfWorkFactory {
    private final DataSource dataSource;

    public JdbcStore(DataSource dataSource) {
        this.dataSource = dataSource;
    }

    @Override
    public UnitOfWork begin() {
        try {
            Connection connection = dataSource.getConnection();
            connection.setAutoCommit(false);
            return new JdbcUnitOfWork(connection);
        } catch (SQLException e) {
            throw new StoreException("could not start a transaction", e);
        }
    }
}
