# ARTIFICIAL SLOWNESS. These waits exist only so the lab has slow tests to
# shard. They stand in for the slow work real suites do (parsing big files,
# calling other services). Nothing in the app needs them.
module ArtificialDelay
  SECONDS = {
    csv_import: 5.0,
    inventory_sync: 8.0,
    report_export: 6.0,
    rate_limiter: 1.0,
  }.freeze

  def artificial_delay(name)
    sleep SECONDS.fetch(name)
  end
end

RSpec.configure { |config| config.include ArtificialDelay }
