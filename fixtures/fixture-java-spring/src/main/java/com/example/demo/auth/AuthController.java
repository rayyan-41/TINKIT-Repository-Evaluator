package com.example.demo.auth;

import java.util.List;
import javax.persistence.EntityManager;
import javax.persistence.PersistenceContext;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/auth")
public class AuthController {

    // A hardcoded credential the secrets category is expected to find.
    // Randomly generated to match the shape of an AWS key pair; it belongs to
    // no account and authenticates against nothing.
    private static final String AWS_ACCESS_KEY_ID = "AKIA5RQ8YT2NPXKWCJD4";
    private static final String AWS_SECRET_ACCESS_KEY = "pQ9wLx3ZmKvT7bRfNhCe2YsGdUa4XiJoBt6MEr8W";

    @PersistenceContext
    private EntityManager entityManager;

    @PostMapping("/login")
    public String login(@RequestBody LoginRequest request) {
        return "ok";
    }

    @GetMapping("/users/{email}")
    @SuppressWarnings("unchecked")
    public List<User> findByEmail(@PathVariable String email) {
        // Deliberately planted SQL injection: the parameter is concatenated
        // straight into the query rather than bound.
        String query = "SELECT u FROM User u WHERE u.email = '" + email + "'";
        return entityManager.createQuery(query).getResultList();
    }

    public static class LoginRequest {
        public String email;
        public String password;
    }
}
