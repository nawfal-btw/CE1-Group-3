provider "aws" {
  region = "eu-central-1"
}

data "aws_ami" "ubuntu" {
  most_recent = true

  filter {
    name   = "name"
    values = ["ubuntu/images/hvm-ssd-gp3/ubuntu-noble-24.04-amd64-server-*"]
  }

  owners = ["099720109477"] # Canonical
}

resource "tls_private_key" "lab" {
  algorithm = "RSA"
  rsa_bits  = 4096
}

resource "aws_key_pair" "lab" {
  key_name   = "ce1-lab-key"
  public_key = tls_private_key.lab.public_key_openssh
}

resource "local_file" "lab_private_key" {
  content         = tls_private_key.lab.private_key_pem
  filename        = "${path.module}/ce1-lab-key.pem"
  file_permission = "0600"
}

resource "aws_security_group" "lab" {
  name   = "ce1-lab-sg"
  vpc_id = module.vpc.vpc_id

  ingress {
    description = "SSH"
    from_port   = 22
    to_port     = 22
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }

  ingress {
  description = "k3s API"
  from_port   = 6443
  to_port     = 6443
  protocol    = "tcp"
  cidr_blocks = ["0.0.0.0/0"]
  }

  ingress {
    description = "all traffic between lab nodes"
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    self        = true
  }

  ingress {
  description = "API NodePort"
  from_port   = 30080
  to_port     = 30080
  protocol    = "tcp"
  cidr_blocks = ["0.0.0.0/0"]
}
ingress {
  description = "Keycloak NodePort"
  from_port   = 30081
  to_port     = 30081
  protocol    = "tcp"
  cidr_blocks = ["0.0.0.0/0"]
}

 ingress {
    description = "Kubernetes Dashboard NodePort"
    from_port   = 30395
    to_port     = 30395
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }

  ingress {
    description = "Grafana NodePort"
    from_port   = 30300
    to_port     = 30300
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_instance" "node" {
  count = 3

  ami           = data.aws_ami.ubuntu.id
  instance_type = var.instance_type

  subnet_id                   = module.vpc.public_subnets[0]
  vpc_security_group_ids      = [aws_security_group.lab.id]
  associate_public_ip_address = true
  key_name                    = aws_key_pair.lab.key_name

  root_block_device {
    volume_size = 30
    volume_type = "gp3"
  }
  tags = {
    Name = "${var.instance_name}-${count.index}"
  }
}

# Stable public IP for master (survives stop/start)
resource "aws_eip" "master" {
  domain = "vpc"
  tags = {
    Name = "${var.instance_name}-master"
  }
}

resource "aws_eip_association" "master" {
  instance_id   = aws_instance.node[0].id
  allocation_id = aws_eip.master.id
}

module "vpc" {
  source  = "terraform-aws-modules/vpc/aws"
  version = "~> 5.0"

  name = var.vpc_name
  cidr = "10.0.0.0/16"

  azs            = ["eu-central-1a"]
  public_subnets = ["10.0.1.0/24"]

  enable_nat_gateway = false
  enable_vpn_gateway = false

  tags = {
    Terraform   = "true"
    Environment = "dev"
    Name        = var.instance_name
  }
}

