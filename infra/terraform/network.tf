locals {
  network_tags = { Environment = "dev" }
  subnets = {
    public-a  = { zone = "a", number = 1, tier = "public" }
    public-b  = { zone = "b", number = 2, tier = "public" }
    private-a = { zone = "a", number = 11, tier = "private" }
    private-b = { zone = "b", number = 12, tier = "private" }
  }
}

resource "aws_vpc" "dev" {
  cidr_block                       = "10.10.0.0/16"
  assign_generated_ipv6_cidr_block = true
  enable_dns_support               = true
  enable_dns_hostnames             = true
  tags                             = merge(local.network_tags, { Name = "landman-dev-vpc" })
}

resource "aws_subnet" "dev" {
  for_each = local.subnets

  vpc_id                          = aws_vpc.dev.id
  availability_zone               = "${var.aws_region}${each.value.zone}"
  cidr_block                      = cidrsubnet(aws_vpc.dev.cidr_block, 8, each.value.number)
  ipv6_cidr_block                 = cidrsubnet(aws_vpc.dev.ipv6_cidr_block, 8, each.value.number)
  assign_ipv6_address_on_creation = true
  map_public_ip_on_launch         = false
  tags                            = merge(local.network_tags, { Name = "landman-dev-${each.key}" })
}

resource "aws_internet_gateway" "dev" {
  vpc_id = aws_vpc.dev.id
  tags   = merge(local.network_tags, { Name = "landman-dev-internet" })
}

resource "aws_egress_only_internet_gateway" "dev" {
  vpc_id = aws_vpc.dev.id
  tags   = merge(local.network_tags, { Name = "landman-dev-ipv6-egress" })
}

resource "aws_route_table" "dev" {
  for_each = toset(["public", "private"])

  vpc_id = aws_vpc.dev.id
  tags   = merge(local.network_tags, { Name = "landman-dev-${each.key}" })
}

resource "aws_route_table_association" "dev" {
  for_each = local.subnets

  subnet_id      = aws_subnet.dev[each.key].id
  route_table_id = aws_route_table.dev[each.value.tier].id
}

resource "aws_route" "public_ipv4" {
  route_table_id         = aws_route_table.dev["public"].id
  destination_cidr_block = "0.0.0.0/0"
  gateway_id             = aws_internet_gateway.dev.id
}

resource "aws_route" "public_ipv6" {
  route_table_id              = aws_route_table.dev["public"].id
  destination_ipv6_cidr_block = "::/0"
  gateway_id                  = aws_internet_gateway.dev.id
}

resource "aws_route" "private_ipv6" {
  route_table_id              = aws_route_table.dev["private"].id
  destination_ipv6_cidr_block = "::/0"
  egress_only_gateway_id      = aws_egress_only_internet_gateway.dev.id
}

resource "aws_route" "private_ipv4" {
  route_table_id         = aws_route_table.dev["private"].id
  destination_cidr_block = "0.0.0.0/0"
  network_interface_id   = aws_instance.nat.primary_network_interface_id
}

resource "aws_vpc_endpoint" "s3" {
  vpc_id            = aws_vpc.dev.id
  service_name      = "com.amazonaws.${var.aws_region}.s3"
  vpc_endpoint_type = "Gateway"
  ip_address_type   = "dualstack"
  route_table_ids   = [for table in aws_route_table.dev : table.id]
  tags              = merge(local.network_tags, { Name = "landman-dev-s3" })
}
