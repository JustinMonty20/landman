resource "aws_instance" "nat" {
  # Amazon Linux 2023 ARM64, 2023.12.20261219.0 in Ohio. Review replacements explicitly.
  ami                    = "ami-08f29b2698171ffb3"
  instance_type          = "t4g.micro"
  subnet_id              = aws_subnet.dev["public-a"].id
  vpc_security_group_ids = [aws_security_group.dev["nat"].id]
  source_dest_check      = false

  metadata_options {
    http_tokens                 = "required"
    http_put_response_hop_limit = 1
  }

  root_block_device {
    encrypted   = true
    volume_type = "gp3"
    volume_size = 8
  }

  # The address attaches after launch. Retry package installation until IPv4 works.
  user_data_replace_on_change = true
  user_data                   = <<-BOOT
    #!/bin/bash
    set -eu
    for attempt in {1..12}; do
      dnf -4 -y install nftables && break
      sleep 10
    done
    command -v nft
    cat > /etc/landman-nat.nft <<'RULES'
    table ip landman {
      chain forward {
        type filter hook forward priority filter; policy drop;
        ct state established,related accept
        ip saddr { ${aws_subnet.dev["private-a"].cidr_block}, ${aws_subnet.dev["private-b"].cidr_block} } ip daddr != ${aws_vpc.dev.cidr_block} accept
      }
      chain postrouting {
        type nat hook postrouting priority srcnat; policy accept;
        ip saddr { ${aws_subnet.dev["private-a"].cidr_block}, ${aws_subnet.dev["private-b"].cidr_block} } masquerade
      }
    }
    RULES
    nft --check --file /etc/landman-nat.nft
    cat > /etc/systemd/system/landman-nat.service <<'UNIT'
    [Unit]
    Description=Forward private IPv4 traffic after loading NAT rules
    After=network-online.target
    Wants=network-online.target
    [Service]
    Type=oneshot
    RemainAfterExit=yes
    ExecStart=/usr/sbin/nft -f /etc/landman-nat.nft
    ExecStart=/usr/sbin/sysctl -w net.ipv4.ip_forward=1
    ExecStop=/usr/sbin/sysctl -w net.ipv4.ip_forward=0
    ExecStop=/usr/sbin/nft delete table ip landman
    [Install]
    WantedBy=multi-user.target
    UNIT
    systemctl daemon-reload
    systemctl enable --now landman-nat.service
  BOOT

  depends_on = [aws_route.public_ipv4, aws_route_table_association.dev, aws_vpc_security_group_egress_rule.internet_v4]
  tags       = merge(local.network_tags, { Name = "landman-dev-nat" })
}

resource "aws_eip" "nat" {
  domain   = "vpc"
  instance = aws_instance.nat.id
  tags     = merge(local.network_tags, { Name = "landman-dev-nat" })
}
