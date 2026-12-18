variable "instance_name" {
  description = "Value of the EC2 instance's Name tag."
  type        = string
  default     = "emergency-server"
}

variable "instance_type" {
  description = "The EC2 instance's type."
  type        = string
  default     = "t3.medium"
}

variable "vpc_name" {
  description = "The name of the VPC."
  type        = string
  default     = "group3-vpc"
}

variable "node_count" {
  description = "Number of EC2 instances."
  type        = number
  default     = 3
}