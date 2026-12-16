package io.github.henrygoodman.allocation.config;

import com.zaxxer.hikari.HikariConfig;
import com.zaxxer.hikari.HikariDataSource;
import io.github.henrygoodman.allocation.adapters.jdbc.JdbcStore;
import io.github.henrygoodman.allocation.adapters.jdbc.JdbcViews;
import io.github.henrygoodman.allocation.adapters.memory.InMemoryStore;
import io.github.henrygoodman.allocation.service.AllocationService;
import io.github.henrygoodman.allocation.service.UnitOfWorkFactory;
import io.github.henrygoodman.allocation.service.Views;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

/**
 * Composition root: the one place that picks concrete adapters. Domain and service classes carry
 * no Spring annotations; Spring only wires them here.
 */
@Configuration
class AppConfig {

    /** The write side and the read side of one store. */
    record Adapters(UnitOfWorkFactory uows, Views views) {}

    @Bean
    Adapters adapters(
            @Value("${allocation.store}") String store,
            @Value("${allocation.db.url}") String url,
            @Value("${allocation.db.user}") String user,
            @Value("${allocation.db.password}") String password) {
        return switch (store) {
            case "memory" -> {
                InMemoryStore memory = new InMemoryStore();
                yield new Adapters(memory, memory);
            }
            case "postgres" -> {
                HikariConfig config = new HikariConfig();
                config.setJdbcUrl(url);
                config.setUsername(user);
                config.setPassword(password);
                HikariDataSource dataSource = new HikariDataSource(config);
                yield new Adapters(new JdbcStore(dataSource), new JdbcViews(dataSource));
            }
            default -> throw new IllegalArgumentException("unknown STORE " + store + "; use memory or postgres");
        };
    }

    @Bean
    AllocationService allocationService(Adapters adapters) {
        return new AllocationService(adapters.uows());
    }

    @Bean
    Views views(Adapters adapters) {
        return adapters.views();
    }
}
