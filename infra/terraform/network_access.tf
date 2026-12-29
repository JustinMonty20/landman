locals {
  database_clients = toset(["api", "ingestion", "property-records", "tax-lambda"])
  outbound_ports = {
    api              = [80, 443, 3478]
    db               = [80, 443, 3478]
    ingestion        = [443]
    property-records = [443]
    tax-lambda       = [443]
    nat              = [80, 443, 3478]
  }
  outbound = merge([for role, ports in local.outbound_ports : {
    for port in ports : "${role}-${port}" => { role = role, port = port }
  }]...)
  nat_sources = merge([for name, subnet in local.subnets : {
    for port in local.outbound_ports.nat : "${name}-${port}" => { subnet = name, port = port }
  } if subnet.tier == "private"]...)
}

resource "aws_security_group" "dev" {
  for_each = local.outbound_ports

  name        = "landman-dev-${each.key}-sg"
  description = "Landman dev ${each.key}"
  vpc_id      = aws_vpc.dev.id
  tags        = merge(local.network_tags, { Name = "landman-dev-${each.key}-sg" })
}

resource "aws_vpc_security_group_ingress_rule" "database" {
  for_each = local.database_clients

  security_group_id            = aws_security_group.dev["db"].id
  referenced_security_group_id = aws_security_group.dev[each.key].id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
}

resource "aws_vpc_security_group_egress_rule" "database" {
  for_each = local.database_clients

  security_group_id            = aws_security_group.dev[each.key].id
  referenced_security_group_id = aws_security_group.dev["db"].id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
}

resource "aws_vpc_security_group_ingress_rule" "nat" {
  for_each = local.nat_sources

  security_group_id = aws_security_group.dev["nat"].id
  cidr_ipv4         = aws_subnet.dev[each.value.subnet].cidr_block
  ip_protocol       = each.value.port == 3478 ? "udp" : "tcp"
  from_port         = each.value.port
  to_port           = each.value.port
}

resource "aws_vpc_security_group_egress_rule" "internet_v4" {
  for_each = local.outbound

  security_group_id = aws_security_group.dev[each.value.role].id
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = each.value.port == 3478 ? "udp" : "tcp"
  from_port         = each.value.port
  to_port           = each.value.port
}

resource "aws_vpc_security_group_egress_rule" "internet_v6" {
  for_each = { for key, rule in local.outbound : key => rule if rule.role != "nat" }

  security_group_id = aws_security_group.dev[each.value.role].id
  cidr_ipv6         = "::/0"
  ip_protocol       = each.value.port == 3478 ? "udp" : "tcp"
  from_port         = each.value.port
  to_port           = each.value.port
}
