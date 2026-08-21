# fixture-java-spring

Design doc §14: exercises JVM-ecosystem detection.

- Java language detection by extension and by `pom.xml`
- Maven manifest detection for the dependencies category, with three
  dependencies pinned to versions carrying published CVEs
- Spring Boot framework detection via `@SpringBootApplication` and
  `org.springframework.boot`
- JPA entities with explicit `@Table` names, column constraints and a
  `@ManyToOne` relationship, for the database category
- Eight annotated endpoints across two domains, for the API category
- One planted SQL injection and one planted AWS-shaped credential, neither of
  which authenticates against anything
