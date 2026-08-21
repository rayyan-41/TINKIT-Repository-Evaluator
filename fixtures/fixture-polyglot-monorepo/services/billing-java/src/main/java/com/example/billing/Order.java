package com.example.billing;

import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.GeneratedValue;
import javax.persistence.Id;
import javax.persistence.Table;

@Entity
@Table(name = "orders")
public class Order {
    @Id
    @GeneratedValue
    private Long id;

    @Column(name = "total_cents", nullable = false)
    private Integer totalCents;

    @Column(name = "status")
    private String status = "pending";

    @Column(name = "user_id")
    private Long userId;
}
