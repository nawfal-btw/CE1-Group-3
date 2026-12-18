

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



resource "aws_instance" "node" {
  count = var.node_count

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


