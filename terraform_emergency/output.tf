output "public_ips" {
  description = "Public IPs: [0]=master Elastic IP (stable), [1]/[2]=workers"
  value = [
    aws_eip.master.public_ip,
    aws_instance.node[1].public_ip,
    aws_instance.node[2].public_ip,
  ]
}

output "master_public_ip" {
  value       = aws_eip.master.public_ip
  description = "Stable Elastic IP for master (SSH / desktop / Keycloak)"
}

output "private_ips" {
  description = "Private IPs: [0]=master, [1]/[2]=workers"
  value       = aws_instance.node[*].private_ip
}

output "nodes" {
  description = "Named node addresses"
  value = {
    master = {
      public_ip  = aws_eip.master.public_ip
      private_ip = aws_instance.node[0].private_ip
    }
    worker1 = {
      public_ip  = aws_instance.node[1].public_ip
      private_ip = aws_instance.node[1].private_ip
    }
    worker2 = {
      public_ip  = aws_instance.node[2].public_ip
      private_ip = aws_instance.node[2].private_ip
    }
  }
}

output "vpc_id" {
  value = module.vpc.vpc_id
}
