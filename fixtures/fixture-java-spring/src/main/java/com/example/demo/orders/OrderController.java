package com.example.demo.orders;

import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/orders")
public class OrderController {

    @GetMapping("")
    public String list() {
        return "[]";
    }

    @GetMapping("/{id}")
    public String get(@PathVariable Long id) {
        return "{}";
    }

    @PostMapping("")
    public String create() {
        return "{}";
    }

    @DeleteMapping("/{id}")
    public String cancel(@PathVariable Long id) {
        return "{}";
    }
}
