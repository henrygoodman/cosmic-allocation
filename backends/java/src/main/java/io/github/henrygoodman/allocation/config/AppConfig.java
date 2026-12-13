package io.github.henrygoodman.allocation.config;

import com.zaxxer.hikari.HikariConfig;
import com.zaxxer.hikari.HikariDataSource;
import io.github.henrygoodman.allocation.adapters.jdbc.JdbcStore;
import io.github.henrygoodman.allocation.adapters.memory.InMemoryStore;
import io.github.henrygoodman.allocation.service.AllocationService;
import io.github.henrygoodman.allocation.service.UnitOfWorkFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

/**
 * Composition root: the one place that picks concrete adapters. Domain and service classes carry
 * no Spring annotations; Spring only wires them here.
 */
@Configuration
class AppConfig {

    @Bean
    UnitOfWorkFactory unitOfWorkFactory(
            @Value("${allocation.store}") String store,
            @Value("${allocation.db.url}") String url,
            @Value("${allocation.db.user}") String user,
            @Value("${allocation.db.password}") String password) {
        return switch (store) {
            case "memory" -> new InMemoryStore();
            case "postgres" -> {
                HikariConfig config = new HikariConfig();
                config.setJdbcUrl(url);
                config.setUsername(user);
                config.setPassword(password);
                yield new JdbcStore(new HikariDataSource(config));
            }
            default -> throw new IllegalArgumentException("unknown STORE " + store + "; use memory or postgres");
        };
    }

    @Bean
    AllocationService allocationService(UnitOfWorkFactory uows) {
        return new AllocationService(uows);
    }
}
