mock_provider "aws" {}

run "private_worker_images" {
  command = plan

  assert {
    condition = (
      aws_ecr_repository.workers.tags["Environment"] == "dev" &&
      aws_ecr_repository.workers.tags["Purpose"] == "worker-images"
    )
    error_message = "Identify the dev repository for worker images."
  }

  assert {
    condition = (
      aws_ecr_repository.workers.name == "landman" &&
      aws_ecr_repository.workers.image_tag_mutability == "IMMUTABLE" &&
      aws_ecr_repository.workers.image_scanning_configuration[0].scan_on_push &&
      !aws_ecr_repository.workers.force_delete
    )
    error_message = "Use the private landman repository with immutable tags, scanning on push and no forced deletion."
  }
}
