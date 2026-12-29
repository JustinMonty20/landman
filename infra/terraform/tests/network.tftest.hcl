mock_provider "aws" {
  mock_resource "aws_vpc" {
    defaults = { ipv6_cidr_block = "2001:db8:100::/56" }
  }
}

run "dual_stack_network" {
  command = apply

  assert {
    condition = (
      aws_vpc.dev.cidr_block == "10.10.0.0/16" && aws_vpc.dev.assign_generated_ipv6_cidr_block &&
      aws_vpc.dev.enable_dns_support && aws_vpc.dev.enable_dns_hostnames &&
      length(aws_subnet.dev) == 4 && alltrue([for key, number in {
        public-a = 1, public-b = 2, private-a = 11, private-b = 12
        } :
        aws_subnet.dev[key].vpc_id == aws_vpc.dev.id &&
        aws_subnet.dev[key].availability_zone == "us-east-2${substr(key, -1, 1)}" &&
        aws_subnet.dev[key].cidr_block == "10.10.${number}.0/24" &&
        aws_subnet.dev[key].ipv6_cidr_block == cidrsubnet("2001:db8:100::/56", 8, number) &&
        aws_subnet.dev[key].assign_ipv6_address_on_creation && !aws_subnet.dev[key].map_public_ip_on_launch &&
        aws_route_table_association.dev[key].subnet_id == aws_subnet.dev[key].id &&
        aws_route_table_association.dev[key].route_table_id == aws_route_table.dev[split("-", key)[0]].id
      ])
    )
    error_message = "Use distinct dual-stack subnets in both zones with explicit route tables and no automatic public IPv4."
  }

  assert {
    condition = (
      aws_route.private_ipv4.route_table_id == aws_route_table.dev["private"].id &&
      aws_route.private_ipv4.destination_cidr_block == "0.0.0.0/0" &&
      aws_route.private_ipv4.network_interface_id == aws_instance.nat.primary_network_interface_id &&
      aws_route.private_ipv6.route_table_id == aws_route_table.dev["private"].id &&
      aws_route.private_ipv6.destination_ipv6_cidr_block == "::/0" &&
      aws_route.private_ipv6.egress_only_gateway_id == aws_egress_only_internet_gateway.dev.id &&
      aws_route.public_ipv4.route_table_id == aws_route_table.dev["public"].id &&
      aws_route.public_ipv6.route_table_id == aws_route_table.dev["public"].id &&
      aws_route.public_ipv4.gateway_id == aws_internet_gateway.dev.id &&
      aws_route.public_ipv6.gateway_id == aws_internet_gateway.dev.id &&
      aws_route.public_ipv4.destination_cidr_block == "0.0.0.0/0" &&
      aws_route.public_ipv6.destination_ipv6_cidr_block == "::/0"
    )
    error_message = "Only public subnets can use the internet gateway directly."
  }

  assert {
    condition = (
      aws_vpc_endpoint.s3.vpc_endpoint_type == "Gateway" &&
      aws_vpc_endpoint.s3.service_name == "com.amazonaws.us-east-2.s3" &&
      aws_vpc_endpoint.s3.ip_address_type == "dualstack" &&
      aws_vpc_endpoint.s3.route_table_ids == toset([aws_route_table.dev["private"].id, aws_route_table.dev["public"].id])
    )
    error_message = "Route both tiers to the Ohio S3 gateway endpoint."
  }

  assert {
    condition = (
      aws_instance.nat.instance_type == "t4g.micro" &&
      aws_instance.nat.subnet_id == aws_subnet.dev["public-a"].id &&
      aws_instance.nat.vpc_security_group_ids == toset([aws_security_group.dev["nat"].id]) &&
      !aws_instance.nat.source_dest_check && aws_instance.nat.user_data_replace_on_change &&
      aws_instance.nat.metadata_options[0].http_tokens == "required" &&
      aws_instance.nat.root_block_device[0].encrypted && aws_eip.nat.instance == aws_instance.nat.id
    )
    error_message = "Use a dedicated public NAT instance with forwarding, encrypted storage and mandatory metadata tokens."
  }

  assert {
    condition = (
      toset(keys(aws_vpc_security_group_ingress_rule.database)) == toset(["api", "ingestion", "property-records", "tax-lambda"]) &&
      alltrue([for role, rule in aws_vpc_security_group_ingress_rule.database :
        rule.security_group_id == aws_security_group.dev["db"].id &&
        rule.referenced_security_group_id == aws_security_group.dev[role].id &&
        rule.ip_protocol == "tcp" && rule.from_port == 5432 && rule.to_port == 5432 &&
        aws_vpc_security_group_egress_rule.database[role].security_group_id == aws_security_group.dev[role].id &&
        aws_vpc_security_group_egress_rule.database[role].referenced_security_group_id == aws_security_group.dev["db"].id
      ]) &&
      length(aws_vpc_security_group_ingress_rule.nat) == 6 &&
      alltrue([for rule in aws_vpc_security_group_ingress_rule.nat :
        rule.security_group_id == aws_security_group.dev["nat"].id &&
        contains(["10.10.11.0/24", "10.10.12.0/24"], rule.cidr_ipv4) &&
        rule.from_port == rule.to_port &&
        (rule.ip_protocol == "udp" ? rule.from_port == 3478 : rule.ip_protocol == "tcp" && contains([80, 443], rule.from_port))
      ])
    )
    error_message = "Allow PostgreSQL only from workload groups and NAT traffic only from private subnets."
  }
}
