output "master_public_ip" {
  description = "Elastic IP of the master."
  value       = aws_eip.master.public_ip
}

output "private_ips" {
  description = "Private IPs of the nodes. Index 0 is the master."
  value       = aws_instance.node[*].private_ip
}

output "public_ips" {
  description = "Public IPs of the nodes. Index 0 is the master."
  value       = aws_instance.node[*].public_ip
}