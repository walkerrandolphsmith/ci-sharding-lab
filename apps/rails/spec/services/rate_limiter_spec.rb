RSpec.describe RateLimiter do
  it "blocks after the limit within the window (artificially slowed a little)" do
    artificial_delay(:rate_limiter)
    now = 0.0
    limiter = described_class.new(limit: 2, window_seconds: 10, clock: -> { now })
    expect([limiter.allow?("ip"), limiter.allow?("ip"), limiter.allow?("ip")]).to eq([true, true, false])
    now = 11.0
    expect(limiter.allow?("ip")).to be(true)
  end
end
