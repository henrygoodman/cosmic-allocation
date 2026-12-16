# Java backend

Java 21, Spring Boot 4 for HTTP and wiring only, plain JDBC with HikariCP (no JPA, no Spring Data,
no JdbcTemplate).

```
domain/              Product (aggregate), Batch, OrderLine, OutOfStock — no framework imports
service/             AllocationService (use cases) and the ports: ProductRepository, UnitOfWork, UnitOfWorkFactory;
                     Views is the read side (plain SQL, no unit of work)
adapters/memory/     InMemoryStore (fake/in-process)
adapters/jdbc/       JdbcStore, JdbcUnitOfWork, JdbcProductRepository, JdbcViews (hand-written SQL)
entrypoints/web/     AllocationController (writes), ViewsController (reads), ApiExceptionHandler
config/AppConfig     composition root: allocation.store=memory|postgres picks the adapter
```

Only `entrypoints` and `config` know about Spring; the domain and service layer are plain Java
and are unit-tested without a Spring context.

```bash
./mvnw test
./mvnw spring-boot:run                               # in-memory store on :8080
STORE=postgres PGHOST=localhost ./mvnw spring-boot:run
```
