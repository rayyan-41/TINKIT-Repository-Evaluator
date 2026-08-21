package com.example.demo.orders;

import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.GeneratedValue;
import javax.persistence.Id;
import javax.persistence.JoinColumn;
import javax.persistence.ManyToOne;
import javax.persistence.Table;
import com.example.demo.auth.User;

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

    @ManyToOne
    @JoinColumn(name = "user_id")
    private User user;
}
