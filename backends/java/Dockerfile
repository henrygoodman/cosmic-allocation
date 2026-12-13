FROM eclipse-temurin:21-jdk AS build
WORKDIR /src
COPY .mvn .mvn
COPY mvnw pom.xml ./
RUN ./mvnw -q -B dependency:go-offline
COPY src src
RUN ./mvnw -q -B package -DskipTests

FROM eclipse-temurin:21-jre
COPY --from=build /src/target/allocation-0.1.0.jar /app/allocation.jar
ENV PORT=8080
EXPOSE 8080
CMD ["java", "-jar", "/app/allocation.jar"]
