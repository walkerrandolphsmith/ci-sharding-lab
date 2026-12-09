class PasswordPolicy
  def self.errors(password)
    errors = []
    errors << "too short" if password.length < 12
    errors << "needs a digit" unless password.match?(/\d/)
    errors << "needs a letter" unless password.match?(/[a-z]/i)
    errors
  end
end
