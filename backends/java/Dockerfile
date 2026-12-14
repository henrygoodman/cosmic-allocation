# Build context is the repo root (see docker-compose.yml), so the shared api/openapi.yaml is visible.
FROM eclipse-temurin:21-jdk AS build
WORKDIR /src/backends/java
COPY backends/java/.mvn .mvn
COPY backends/java/mvnw backends/java/pom.xml ./
RUN ./mvnw -q -B dependency:go-offline
COPY api/openapi.yaml /src/api/openapi.yaml
COPY backends/java/src src
RUN ./mvnw -q -B package -DskipTests

FROM eclipse-temurin:21-jre
COPY --from=build /src/backends/java/target/allocation-0.1.0.jar /app/allocation.jar
ENV PORT=8080
EXPOSE 8080
CMD ["java", "-jar", "/app/allocation.jar"]
